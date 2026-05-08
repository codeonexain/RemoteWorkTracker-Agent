//go:build windows

package config

import "github.com/danieljoos/wincred"

const credTarget = "RemoteWorkAgentTokens"

func SaveTokens(accessToken, refreshToken string) error {
	cred := wincred.NewGenericCredential(credTarget)
	cred.CredentialBlob = []byte(accessToken + "\n" + refreshToken)
	cred.Persist = wincred.PersistLocalMachine
	return cred.Write()
}

func LoadTokens() (accessToken, refreshToken string, err error) {
	cred, err := wincred.GetGenericCredential(credTarget)
	if err != nil {
		return "", "", err
	}
	blob := string(cred.CredentialBlob)
	parts := split2(blob, '\n')
	if len(parts) < 2 {
		return blob, "", nil
	}
	return parts[0], parts[1], nil
}

func split2(s string, sep rune) []string {
	var res []string
	cur := ""
	for _, c := range s {
		if c == sep {
			res = append(res, cur)
			cur = ""
		} else {
			cur += string(c)
		}
	}
	res = append(res, cur)
	return res
}
