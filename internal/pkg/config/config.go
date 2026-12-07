package config

import (
	"encoding/json"
	"errors"
	"log"
	"math"
	"os"
	"path/filepath"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/pkg/crypto"
)

const DefaultPanelRatio = 0.44

func NormalizePanelRatio(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return DefaultPanelRatio
	}
	if value <= 0.05 || value >= 0.95 {
		return DefaultPanelRatio
	}
	return value
}

func ClonePanelRatios(values map[string]float64) map[string]float64 {
	if len(values) == 0 {
		return nil
	}

	cloned := make(map[string]float64, len(values))
	for key, value := range values {
		cloned[key] = NormalizePanelRatio(value)
	}
	return cloned
}

type FileConfigStore struct {
	filePath string
}

func NewFileConfigStore(fileName string) *FileConfigStore {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	dir := filepath.Join(home, ".config", "monostack")
	return &FileConfigStore{
		filePath: filepath.Join(dir, fileName),
	}
}

func NewFileConfigStoreFromPath(path string) *FileConfigStore {
	return &FileConfigStore{filePath: path}
}

func (s *FileConfigStore) Path() string {
	return s.filePath
}

var _ domain.PathProvider = (*FileConfigStore)(nil)

func writeFileAtomic(filePath string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".monostack-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpPath, filePath); err != nil {
		cleanup()
		return err
	}
	return nil
}

func encryptSecretFields(cfg *domain.AWSConfig) error {
	if cfg == nil {
		return nil
	}
	if cfg.AccessKeyID != "" {
		enc, err := crypto.Encrypt([]byte(cfg.AccessKeyID))
		if err != nil {
			return err
		}
		cfg.AccessKeyIDEnc = enc
		cfg.AccessKeyID = ""
	} else {
		cfg.AccessKeyIDEnc = ""
	}
	if cfg.SecretAccessKey != "" {
		enc, err := crypto.Encrypt([]byte(cfg.SecretAccessKey))
		if err != nil {
			return err
		}
		cfg.SecretAccessKeyEnc = enc
		cfg.SecretAccessKey = ""
	} else {
		cfg.SecretAccessKeyEnc = ""
	}
	if cfg.SessionToken != "" {
		enc, err := crypto.Encrypt([]byte(cfg.SessionToken))
		if err != nil {
			return err
		}
		cfg.SessionTokenEnc = enc
		cfg.SessionToken = ""
	} else {
		cfg.SessionTokenEnc = ""
	}
	return nil
}

func decryptSecretFields(cfg *domain.AWSConfig) {
	if cfg == nil {
		return
	}
	if cfg.AccessKeyIDEnc != "" {
		dec, err := crypto.Decrypt(cfg.AccessKeyIDEnc)
		if err != nil {
			log.Printf("monostack: WARNING: failed to decrypt stored AccessKeyID (machine key may have changed). Please re-enter credentials in Settings.")
			cfg.AccessKeyIDEnc = ""
		} else {
			cfg.AccessKeyID = string(dec)
		}
	}
	if cfg.SecretAccessKeyEnc != "" {
		dec, err := crypto.Decrypt(cfg.SecretAccessKeyEnc)
		if err != nil {
			log.Printf("monostack: WARNING: failed to decrypt stored SecretAccessKey (machine key may have changed). Please re-enter credentials in Settings.")
			cfg.SecretAccessKeyEnc = ""
		} else {
			cfg.SecretAccessKey = string(dec)
		}
	}
	if cfg.SessionTokenEnc != "" {
		dec, err := crypto.Decrypt(cfg.SessionTokenEnc)
		if err != nil {
			log.Printf("monostack: WARNING: failed to decrypt stored SessionToken (machine key may have changed). Please re-enter credentials in Settings.")
			cfg.SessionTokenEnc = ""
		} else {
			cfg.SessionToken = string(dec)
		}
	}
}

func cloneSingleConfig(src *domain.AWSConfig) *domain.AWSConfig {
	if src == nil {
		return nil
	}
	cp := *src
	cp.PanelRatios = ClonePanelRatios(src.PanelRatios)
	if src.EnabledServices != nil {
		cp.EnabledServices = append([]string(nil), src.EnabledServices...)
	}
	cp.Profiles = nil
	return &cp
}

func cloneConfigDeep(src *domain.AWSConfig) *domain.AWSConfig {
	if src == nil {
		return &domain.AWSConfig{}
	}
	cp := *src
	cp.PanelRatios = ClonePanelRatios(src.PanelRatios)
	cp.EnabledServices = domain.NormalizeEnabledServices(src.EnabledServices)
	cp.LeftPanelRatio = NormalizePanelRatio(src.LeftPanelRatio)
	if src.Profiles != nil {
		cp.Profiles = make(map[string]*domain.AWSConfig, len(src.Profiles))
		for k, v := range src.Profiles {
			if v != nil {
				cp.Profiles[k] = cloneSingleConfig(v)
			}
		}
	}
	return &cp
}

func (s *FileConfigStore) Load() (*domain.AWSConfig, error) {
	if _, err := os.Stat(s.filePath); errors.Is(err, os.ErrNotExist) {
		defaultConfig := s.defaultConfig()
		_ = s.Save(defaultConfig)
		return defaultConfig, nil
	}

	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return nil, err
	}

	var cfg domain.AWSConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	cfg.LeftPanelRatio = NormalizePanelRatio(cfg.LeftPanelRatio)
	cfg.PanelRatios = ClonePanelRatios(cfg.PanelRatios)
	cfg.EnabledServices = domain.NormalizeEnabledServices(cfg.EnabledServices)

	if len(cfg.Profiles) == 0 {
		cfg.Profiles = map[string]*domain.AWSConfig{
			"default": {
				ServiceName:        cfg.ServiceName,
				EndpointURL:        cfg.EndpointURL,
				Region:             cfg.Region,
				AWSProfile:         cfg.AWSProfile,
				AccessKeyID:        cfg.AccessKeyID,
				SecretAccessKey:    cfg.SecretAccessKey,
				SessionToken:       cfg.SessionToken,
				AccessKeyIDEnc:     cfg.AccessKeyIDEnc,
				SecretAccessKeyEnc: cfg.SecretAccessKeyEnc,
				SessionTokenEnc:    cfg.SessionTokenEnc,
				UseMock:            cfg.UseMock,
				LeftPanelRatio:     cfg.LeftPanelRatio,
				PanelRatios:        ClonePanelRatios(cfg.PanelRatios),
				EnabledServices:    append([]string(nil), cfg.EnabledServices...),
				SnapshotPath:       cfg.SnapshotPath,
				Theme:              cfg.Theme,
			},
		}
		cfg.ActiveProfile = "default"
		_ = s.writeRaw(&cfg)
	}

	if cfg.ActiveProfile != "" {
		if profile, ok := cfg.Profiles[cfg.ActiveProfile]; ok && profile != nil {
			s.overlayProfile(&cfg, profile)
		}
	}

	decryptSecretFields(&cfg)
	cfg = s.applyEnvOverrides(cfg)

	return &cfg, nil
}

func (s *FileConfigStore) overlayProfile(cfg *domain.AWSConfig, profile *domain.AWSConfig) {
	if profile.ServiceName != "" {
		cfg.ServiceName = profile.ServiceName
	}
	// Always overlay EndpointURL so switching from a LocalStack/MiniStack profile
	// to a real AWS profile (empty EndpointURL) clears the local endpoint.
	cfg.EndpointURL = profile.EndpointURL
	if profile.Region != "" {
		cfg.Region = profile.Region
	}
	cfg.AWSProfile = profile.AWSProfile
	cfg.AccessKeyID = profile.AccessKeyID
	cfg.SecretAccessKey = profile.SecretAccessKey
	cfg.SessionToken = profile.SessionToken
	cfg.AccessKeyIDEnc = profile.AccessKeyIDEnc
	cfg.SecretAccessKeyEnc = profile.SecretAccessKeyEnc
	cfg.SessionTokenEnc = profile.SessionTokenEnc
	cfg.UseMock = profile.UseMock
	if profile.LeftPanelRatio > 0 {
		cfg.LeftPanelRatio = profile.LeftPanelRatio
	}
	if profile.PanelRatios != nil {
		cfg.PanelRatios = ClonePanelRatios(profile.PanelRatios)
	}
	if len(profile.EnabledServices) > 0 {
		cfg.EnabledServices = append([]string(nil), profile.EnabledServices...)
	}
	if profile.SnapshotPath != "" {
		cfg.SnapshotPath = profile.SnapshotPath
	}
	if profile.Theme != "" {
		cfg.Theme = profile.Theme
	}
}

func (s *FileConfigStore) syncToProfile(cfg *domain.AWSConfig) {
	if cfg.ActiveProfile == "" || cfg.Profiles == nil {
		return
	}
	profile, ok := cfg.Profiles[cfg.ActiveProfile]
	if !ok || profile == nil {
		profile = &domain.AWSConfig{}
		cfg.Profiles[cfg.ActiveProfile] = profile
	}
	profile.ServiceName = cfg.ServiceName
	profile.EndpointURL = cfg.EndpointURL
	profile.Region = cfg.Region
	profile.AWSProfile = cfg.AWSProfile
	profile.AccessKeyID = cfg.AccessKeyID
	profile.SecretAccessKey = cfg.SecretAccessKey
	profile.SessionToken = cfg.SessionToken
	profile.AccessKeyIDEnc = cfg.AccessKeyIDEnc
	profile.SecretAccessKeyEnc = cfg.SecretAccessKeyEnc
	profile.SessionTokenEnc = cfg.SessionTokenEnc
	profile.UseMock = cfg.UseMock
	profile.LeftPanelRatio = cfg.LeftPanelRatio
	profile.PanelRatios = ClonePanelRatios(cfg.PanelRatios)
	profile.EnabledServices = append([]string(nil), cfg.EnabledServices...)
	profile.SnapshotPath = cfg.SnapshotPath
	profile.Theme = cfg.Theme
}

func (s *FileConfigStore) writeRaw(cfg *domain.AWSConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.filePath, data, 0600)
}

func (s *FileConfigStore) Save(cfg *domain.AWSConfig) error {
	persistCfg := cloneConfigDeep(cfg)
	if cfg != nil {
		if err := encryptSecretFields(persistCfg); err != nil {
			return err
		}

		s.syncToProfile(persistCfg)

		for _, profile := range persistCfg.Profiles {
			if profile == nil {
				continue
			}
			// Only re-encrypt profiles that still carry plaintext fields.
			if profile.AccessKeyID != "" || profile.SecretAccessKey != "" || profile.SessionToken != "" {
				if err := encryptSecretFields(profile); err != nil {
					return err
				}
			}
		}
	}

	return s.writeRaw(persistCfg)
}

var _ domain.ConfigStore = (*FileConfigStore)(nil)

func (s *FileConfigStore) ListProfiles() ([]string, error) {
	cfg, err := s.Load()
	if err != nil {
		return nil, err
	}
	if cfg.Profiles == nil {
		return nil, nil
	}
	names := make([]string, 0, len(cfg.Profiles))
	for name := range cfg.Profiles {
		names = append(names, name)
	}
	return names, nil
}

func (s *FileConfigStore) SwitchProfile(name string) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	if cfg.Profiles == nil {
		return nil
	}
	if _, ok := cfg.Profiles[name]; !ok {
		return nil
	}
	cfg.ActiveProfile = name
	if profile := cfg.Profiles[name]; profile != nil {
		s.overlayProfile(cfg, profile)
	}
	decryptSecretFields(cfg)
	return s.Save(cfg)
}

func (s *FileConfigStore) SaveProfile(name string, profileCfg *domain.AWSConfig) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]*domain.AWSConfig)
	}
	entry := cloneSingleConfig(profileCfg)
	if entry == nil {
		entry = &domain.AWSConfig{}
	}
	cfg.Profiles[name] = entry
	cfg.ActiveProfile = name
	s.overlayProfile(cfg, entry)
	return s.Save(cfg)
}

func (s *FileConfigStore) defaultConfig() *domain.AWSConfig {
	return &domain.AWSConfig{
		ServiceName:     "MiniStack",
		EndpointURL:     "http://localhost:4566",
		Region:          "us-east-1",
		UseMock:         false,
		LeftPanelRatio:  DefaultPanelRatio,
		EnabledServices: domain.DefaultEnabledServices(),
		SnapshotPath:    "",
	}
}

func (s *FileConfigStore) applyEnvOverrides(cfg domain.AWSConfig) domain.AWSConfig {
	if v := os.Getenv("AWS_REGION"); v != "" && cfg.Region == "" {
		cfg.Region = v
	}
	if v := os.Getenv("AWS_PROFILE"); v != "" && cfg.AWSProfile == "" {
		cfg.AWSProfile = v
	}
	if v := os.Getenv("MONOSTACK_ACCESS_KEY"); v != "" {
		cfg.AccessKeyID = v
	}
	if v := os.Getenv("MONOSTACK_SECRET_KEY"); v != "" {
		cfg.SecretAccessKey = v
	}
	if v := os.Getenv("AWS_ACCESS_KEY_ID"); v != "" && cfg.AccessKeyID == "" {
		cfg.AccessKeyID = v
	}
	if v := os.Getenv("AWS_SECRET_ACCESS_KEY"); v != "" && cfg.SecretAccessKey == "" {
		cfg.SecretAccessKey = v
	}
	if v := os.Getenv("AWS_SESSION_TOKEN"); v != "" && cfg.SessionToken == "" {
		cfg.SessionToken = v
	}
	return cfg
}

func (s *FileConfigStore) DeleteProfile(name string) error {
	cfg, err := s.Load()
	if err != nil {
		return err
	}
	if cfg.Profiles == nil {
		return nil
	}
	delete(cfg.Profiles, name)
	if cfg.ActiveProfile == name {
		cfg.ActiveProfile = ""
		for n := range cfg.Profiles {
			cfg.ActiveProfile = n
			if profile := cfg.Profiles[n]; profile != nil {
				s.overlayProfile(cfg, profile)
			}
			break
		}
		decryptSecretFields(cfg)
	}
	return s.Save(cfg)
}
