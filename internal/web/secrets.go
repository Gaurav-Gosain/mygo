//go:build js

package web

import "github.com/Gaurav-Gosain/mygo/v2/internal/platform"

func (*Backend) Secrets() platform.Secrets { return secrets{} }

type secrets struct{}

func (secrets) SetSecret(string, string, []byte, platform.SecretOptions) error {
	return platform.ErrUnsupported
}
func (secrets) Secret(string, string, string) ([]byte, error) { return nil, platform.ErrUnsupported }
func (secrets) DeleteSecret(string, string) error             { return platform.ErrUnsupported }
