//go:build windows

package config

import "github.com/danieljoos/wincred"

const credTarget = "RemoteWorkAgentTokens"

func SaveTokens(accessToken, refreshToken string) error {
	cred := wincred.NewGenericCredential(credTarget)
	cred.CredentialBlob = []byte(accessToken + "\n" + refreshToken)
	cred.Persist = wincred.PersistLocalMachine
	_ = cred.Write() // best-effort; file store is the cross-session source of truth
	return SaveTokensFile(accessToken, refreshToken)
}

func LoadTokens() (accessToken, refreshToken string, err error) {
	// Prefer shared file next to agent_config.json (works for LocalSystem service + UI).
	if a, r, ferr := LoadTokensFile(); ferr == nil && a != "" {
		return a, r, nil
	}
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

func DeleteTokens() error {
	_ = DeleteTokensFile()
	cred, err := wincred.GetGenericCredential(credTarget)
	if err != nil {
		return nil
	}
	return cred.Delete()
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
