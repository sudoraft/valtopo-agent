package i18n

import "golang.org/x/sys/windows"

// systemLocale returns the user's Windows locale name (for example "tr-TR").
func systemLocale() string {
	languages, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(languages) == 0 {
		return ""
	}
	return languages[0]
}
