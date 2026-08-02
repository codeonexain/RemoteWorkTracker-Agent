//go:build !windows

package config

func SaveTokens(accessToken, refreshToken string) error {
	return SaveTokensFile(accessToken, refreshToken)
}

func LoadTokens() (accessToken, refreshToken string, err error) {
	return LoadTokensFile()
}

func DeleteTokens() error {
	return DeleteTokensFile()
}
