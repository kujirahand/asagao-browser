package locale

import "golang.org/x/sys/windows"

// DisplayLanguage returns the current user's primary Windows display language.
func DisplayLanguage() string {
	languages, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(languages) == 0 {
		return ""
	}
	return languages[0]
}
