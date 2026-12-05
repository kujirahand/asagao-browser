package scripting

import (
	"reflect"
	"strings"
	"testing"
)

func TestNavigatorPlatform(t *testing.T) {
	cases := []struct {
		goos, goarch, want string
	}{
		{"darwin", "arm64", "MacIntel"},
		{"darwin", "amd64", "MacIntel"},
		{"windows", "amd64", "Win32"},
		{"linux", "amd64", "Linux x86_64"},
		{"linux", "arm64", "Linux aarch64"},
		{"linux", "386", "Linux i686"},
		{"freebsd", "amd64", "freebsd amd64"},
	}
	for _, tc := range cases {
		if got := navigatorPlatform(tc.goos, tc.goarch); got != tc.want {
			t.Errorf("navigatorPlatform(%q, %q) = %q, want %q", tc.goos, tc.goarch, got, tc.want)
		}
	}
}

func TestDetectLanguages(t *testing.T) {
	cases := []struct {
		name   string
		env    map[string]string
		native string
		want   []string
	}{
		{
			name: "ja_JP.UTF-8",
			env:  map[string]string{"LANG": "ja_JP.UTF-8"},
			want: []string{"ja-JP", "ja"},
		},
		{
			name: "LC_ALL overrides LANG",
			env:  map[string]string{"LANG": "ja_JP.UTF-8", "LC_ALL": "fr_FR.UTF-8@euro"},
			want: []string{"fr-FR", "fr"},
		},
		{
			name: "C locale falls back",
			env:  map[string]string{"LANG": "C.UTF-8"},
			want: []string{"en-US", "en"},
		},
		{
			name: "POSIX falls back",
			env:  map[string]string{"LANG": "POSIX"},
			want: []string{"en-US", "en"},
		},
		{
			name: "empty falls back",
			env:  map[string]string{},
			want: []string{"en-US", "en"},
		},
		{
			name:   "language only",
			env:    map[string]string{"LANG": "ja"},
			native: "en-US",
			want:   []string{"ja"},
		},
		{
			name:   "Windows display language without environment",
			native: "ja-JP",
			want:   []string{"ja-JP", "ja"},
		},
		{
			name:   "C locale uses Windows display language",
			env:    map[string]string{"LANG": "C.UTF-8"},
			native: "ja-JP",
			want:   []string{"ja-JP", "ja"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := detectLanguages(func(k string) string { return tc.env[k] }, func() string { return tc.native })
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("detectLanguages() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNewNavigatorInfo(t *testing.T) {
	info := newNavigatorInfo()
	if info.UserAgent != DefaultUserAgent {
		t.Errorf("UserAgent = %q, want %q", info.UserAgent, DefaultUserAgent)
	}
	if !strings.HasPrefix(info.AppVersion, "5.0 ") {
		t.Errorf("AppVersion = %q, want prefix \"5.0 \"", info.AppVersion)
	}
	if info.HardwareConcurrency < 1 {
		t.Errorf("HardwareConcurrency = %d, want >= 1", info.HardwareConcurrency)
	}
}

func TestValidateUserAgent(t *testing.T) {
	valid := []string{
		"",
		DefaultUserAgent,
		"Mozilla/5.0 (X11; Linux x86_64) CustomBrowser/1.0",
		strings.Repeat("a", MaxUserAgentBytes),
	}
	for _, ua := range valid {
		if err := ValidateUserAgent(ua); err != nil {
			t.Errorf("ValidateUserAgent(%q) = %v, want nil", ua, err)
		}
	}
	invalid := []string{
		"Custom\r\nInjected: yes",
		"Custom\nBrowser",
		"Custom\tBrowser",
		"Custom\x00Browser",
		"Custom\x7fBrowser",
		"Mozilla/5.0 （全角）",
		"   ",
		strings.Repeat("a", MaxUserAgentBytes+1),
	}
	for _, ua := range invalid {
		if err := ValidateUserAgent(ua); err == nil {
			t.Errorf("ValidateUserAgent(%q) = nil, want error", ua)
		}
	}
}

func TestResolveUserAgent(t *testing.T) {
	if got := ResolveUserAgent(""); got != DefaultUserAgent {
		t.Errorf("ResolveUserAgent(\"\") = %q, want %q", got, DefaultUserAgent)
	}
	const custom = "CustomBrowser/1.0"
	if got := ResolveUserAgent(custom); got != custom {
		t.Errorf("ResolveUserAgent(%q) = %q, want %q", custom, got, custom)
	}
}
