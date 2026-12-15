// Package config declares the media service's environment contract.
package config

import (
	"github.com/someguy3021/hypermarket-platform/pkg/config"
)

type Config struct {
	config.Base

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8093"` // 8091 belongs to inference
	// Local storage directory (volume-backed in compose/k8s).
	StorageDir string `env:"MEDIA_DIR" envDefault:"./data/media"`
}

func Load() Config {
	return config.MustParse[Config]()
}
