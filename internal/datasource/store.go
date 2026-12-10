package datasource

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"pg2dm/internal/dm"
	"pg2dm/internal/model"
)

const Version = 1

var (
	ErrNotFound      = errors.New("数据源不存在")
	ErrDuplicateName = errors.New("数据源名称已存在")
)

type ValidationError struct {
	Message string
}

func (validation *ValidationError) Error() string {
	return validation.Message
}

type DataSource struct {
	ID     string                 `json:"id"`
	Name   string                 `json:"name"`
	Kind   string                 `json:"kind"`
	Config model.ConnectionConfig `json:"config"`
}

type Summary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Database    string `json:"database"`
	User        string `json:"user"`
	HasPassword bool   `json:"hasPassword"`
}

// InputConfig 使用指针区分“未传密码”和“显式清空密码”。
type InputConfig struct {
	Host     string  `json:"host"`
	Port     int     `json:"port"`
	Database string  `json:"database,omitempty"`
	User     string  `json:"user"`
	Password *string `json:"password"`
}

type Input struct {
	Name   string      `json:"name"`
	Kind   string      `json:"kind"`
	Config InputConfig `json:"config"`
}

type fileData struct {
	Version     int           `json:"version"`
	DataSources *[]DataSource `json:"datasources"`
}

type Store struct {
	mu          sync.RWMutex
	path        string
	dataSources []DataSource
	index       map[string]int
}

func DefaultPath() string {
	if value := strings.TrimSpace(os.Getenv("PG2DM_DATASOURCES_FILE")); value != "" {
		return value
	}
	return filepath.Join("config", "datasources.json")
}

func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("数据源文件路径不能为空")
	}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return newStore(path, make([]DataSource, 0)), nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取数据源文件失败: %w", err)
	}

	var file fileData
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return nil, errors.New("数据源文件格式无效")
	}
	if err := ensureEOF(decoder); err != nil {
		return nil, err
	}
	if file.Version != Version {
		return nil, fmt.Errorf("数据源文件 version 不支持: %d", file.Version)
	}
	if file.DataSources == nil {
		return nil, errors.New("数据源文件 datasources 必须是数组")
	}
	dataSources := *file.DataSources

	seenIDs := make(map[string]struct{}, len(dataSources))
	seenNames := make(map[string]struct{}, len(dataSources))
	for position, item := range dataSources {
		if err := validateStored(item); err != nil {
			return nil, fmt.Errorf("第 %d 条数据源无效: %w", position+1, err)
		}
		if _, exists := seenIDs[item.ID]; exists {
			return nil, errors.New("数据源文件存在重复 ID")
		}
		if _, exists := seenNames[item.Name]; exists {
			return nil, errors.New("数据源文件存在重复名称")
		}
		seenIDs[item.ID] = struct{}{}
		seenNames[item.Name] = struct{}{}
	}
	return newStore(path, dataSources), nil
}

func newStore(path string, dataSources []DataSource) *Store {
	store := &Store{
		path:        path,
		dataSources: dataSources,
		index:       make(map[string]int, len(dataSources)),
	}
	store.rebuildIndex()
	return store
}

func (store *Store) List(kind string) []Summary {
	store.mu.RLock()
	defer store.mu.RUnlock()
	result := make([]Summary, 0, len(store.dataSources))
	for _, item := range store.dataSources {
		if kind != "" && item.Kind != kind {
			continue
		}
		result = append(result, summarize(item))
	}
	return result
}

func (store *Store) Get(id string) (DataSource, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	position, exists := store.index[id]
	if !exists {
		return DataSource{}, false
	}
	return store.dataSources[position], true
}

func (store *Store) Create(input Input) (Summary, error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	name, kind, config, err := normalizeInput(input, "")
	if err != nil {
		return Summary{}, err
	}
	if store.nameExistsLocked(name, "") {
		return Summary{}, ErrDuplicateName
	}
	id, err := store.newIDLocked()
	if err != nil {
		return Summary{}, err
	}
	item := DataSource{ID: id, Name: name, Kind: kind, Config: config}
	next := make([]DataSource, 0, len(store.dataSources)+1)
	next = append(next, store.dataSources...)
	next = append(next, item)
	if err := saveFile(store.path, next); err != nil {
		return Summary{}, err
	}
	store.publish(next)
	return summarize(item), nil
}

func (store *Store) Update(id string, input Input) (Summary, error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	position, exists := store.index[id]
	if !exists {
		return Summary{}, ErrNotFound
	}
	current := store.dataSources[position]
	name, kind, config, err := normalizeInput(input, current.Config.Password)
	if err != nil {
		return Summary{}, err
	}
	if store.nameExistsLocked(name, id) {
		return Summary{}, ErrDuplicateName
	}
	nextItem := DataSource{ID: id, Name: name, Kind: kind, Config: config}
	next := make([]DataSource, len(store.dataSources))
	copy(next, store.dataSources)
	next[position] = nextItem
	if err := saveFile(store.path, next); err != nil {
		return Summary{}, err
	}
	store.publish(next)
	return summarize(nextItem), nil
}

func (store *Store) Delete(id string) error {
	store.mu.Lock()
	defer store.mu.Unlock()

	position, exists := store.index[id]
	if !exists {
		return ErrNotFound
	}
	next := make([]DataSource, 0, len(store.dataSources)-1)
	for index, item := range store.dataSources {
		if index == position {
			continue
		}
		next = append(next, item)
	}
	if err := saveFile(store.path, next); err != nil {
		return err
	}
	store.publish(next)
	return nil
}

func (store *Store) newIDLocked() (string, error) {
	for attempt := 0; attempt < 8; attempt++ {
		buffer := make([]byte, 16)
		if _, err := rand.Read(buffer); err != nil {
			return "", fmt.Errorf("生成数据源 ID 失败: %w", err)
		}
		value := hex.EncodeToString(buffer)
		if _, exists := store.index[value]; !exists {
			return value, nil
		}
	}
	return "", errors.New("生成数据源 ID 失败")
}

func (store *Store) nameExistsLocked(name, exceptID string) bool {
	for _, item := range store.dataSources {
		if item.ID != exceptID && item.Name == name {
			return true
		}
	}
	return false
}

func (store *Store) publish(dataSources []DataSource) {
	store.dataSources = dataSources
	store.rebuildIndex()
}

func (store *Store) rebuildIndex() {
	store.index = make(map[string]int, len(store.dataSources))
	for position, item := range store.dataSources {
		store.index[item.ID] = position
	}
}

func normalizeInput(input Input, currentPassword string) (string, string, model.ConnectionConfig, error) {
	name := strings.TrimSpace(input.Name)
	kind := strings.ToLower(strings.TrimSpace(input.Kind))
	password := currentPassword
	if input.Config.Password != nil {
		password = *input.Config.Password
	}
	config := model.ConnectionConfig{
		Host:     strings.TrimSpace(input.Config.Host),
		Port:     input.Config.Port,
		Database: strings.TrimSpace(input.Config.Database),
		User:     strings.TrimSpace(input.Config.User),
		Password: password,
	}
	if err := validateName(name); err != nil {
		return "", "", model.ConnectionConfig{}, err
	}
	if err := validateKind(kind); err != nil {
		return "", "", model.ConnectionConfig{}, err
	}
	if err := validateConfig(kind, config); err != nil {
		return "", "", model.ConnectionConfig{}, err
	}
	return name, kind, config, nil
}

func validateStored(item DataSource) error {
	if strings.TrimSpace(item.ID) == "" {
		return &ValidationError{Message: "id 不能为空"}
	}
	if item.Name != strings.TrimSpace(item.Name) {
		return &ValidationError{Message: "name 首尾不能有空白"}
	}
	if err := validateName(item.Name); err != nil {
		return err
	}
	if item.Kind != "pg" && item.Kind != "dm" {
		return &ValidationError{Message: "kind 必须是 pg 或 dm"}
	}
	return validateConfig(item.Kind, item.Config)
}

func validateName(name string) error {
	if name == "" {
		return &ValidationError{Message: "name 不能为空"}
	}
	if utf8.RuneCountInString(name) > 100 {
		return &ValidationError{Message: "name 不能超过 100 个字符"}
	}
	return nil
}

func validateKind(kind string) error {
	if kind != "pg" && kind != "dm" {
		return &ValidationError{Message: "kind 必须是 pg 或 dm"}
	}
	return nil
}

func validateConfig(kind string, config model.ConnectionConfig) error {
	if err := model.ValidateConnection(config, kind == "pg"); err != nil {
		return &ValidationError{Message: err.Error()}
	}
	if kind == "dm" {
		if _, err := dm.BuildDSN(config); err != nil {
			return &ValidationError{Message: err.Error()}
		}
	}
	return nil
}

func summarize(item DataSource) Summary {
	return Summary{
		ID:          item.ID,
		Name:        item.Name,
		Kind:        item.Kind,
		Host:        item.Config.Host,
		Port:        item.Config.Port,
		Database:    item.Config.Database,
		User:        item.Config.User,
		HasPassword: item.Config.Password != "",
	}
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("数据源文件只能包含一个 JSON 对象")
	}
	return nil
}

func saveFile(path string, dataSources []DataSource) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("创建数据源目录失败: %w", err)
	}
	content, err := json.MarshalIndent(fileData{Version: Version, DataSources: &dataSources}, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化数据源失败: %w", err)
	}
	content = append(content, '\n')

	tempFile, err := os.CreateTemp(directory, ".datasources-*.tmp")
	if err != nil {
		return fmt.Errorf("创建数据源临时文件失败: %w", err)
	}
	tempPath := tempFile.Name()
	cleanup := func() {
		_ = tempFile.Close()
		_ = os.Remove(tempPath)
	}
	if err := tempFile.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("设置数据源临时文件权限失败: %w", err)
	}
	if _, err := tempFile.Write(content); err != nil {
		cleanup()
		return fmt.Errorf("写入数据源临时文件失败: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("同步数据源临时文件失败: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("关闭数据源临时文件失败: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("替换数据源文件失败: %w", err)
	}
	return nil
}
