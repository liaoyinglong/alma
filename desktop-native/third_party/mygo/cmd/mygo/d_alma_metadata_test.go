package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Use the actual config/metadata generators, not a string-built mock
// package, without installing apps, invoking signing or running NSIS.
func TestDAlmaGeneratedPackageMetadata(t *testing.T) {
	c, err := loadConfig(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "D-Alma" || c.Identifier != "com.liaoyinglong.dalma" || c.slug() != "d-alma" {
		t.Fatal(c.Name, c.Identifier, c.slug())
	}
	plist := string(infoPlist(c, c.executableName(), "", ""))
	nsi, err := installerScript(c, "d-alma-setup.exe", "D-Alma.exe", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	desktop := linuxDesktopEntry(c, "/opt/d-alma/d-alma", "d-alma")
	for n, check := range map[string]struct {
		body string
		must []string
	}{
		"macOS Info.plist": {plist, []string{"<key>CFBundleIdentifier</key>", "<string>com.liaoyinglong.dalma</string>", "<key>CFBundleDisplayName</key>", "<string>D-Alma</string>", "<key>CFBundleURLSchemes</key>", "<string>d-alma</string>"}},
		"Windows NSIS":     {nsi, []string{`InstallDir "$LOCALAPPDATA\Programs\D-Alma"`, `Software\Microsoft\Windows\CurrentVersion\Uninstall\com.liaoyinglong.dalma`, "D-Alma.lnk", "D-Alma.exe", "d-alma"}},
		"Linux desktop":    {desktop, []string{"Name=D-Alma", "Exec=/opt/d-alma/d-alma %U", "Icon=d-alma", "MimeType=x-scheme-handler/d-alma;"}},
	} {
		for _, v := range check.must {
			if !strings.Contains(check.body, v) {
				t.Fatalf("%s missing %q", n, v)
			}
		}
		for _, bad := range []string{"com.yetone.alma", "x-scheme-handler/alma;", "53efb302-dbc3-52a1-8bb5-041beae96976"} {
			if strings.Contains(check.body, bad) {
				t.Fatalf("%s includes upstream installation identity %q", n, bad)
			}
		}
	}
	if dir := os.Getenv("D_ALMA_METADATA_SHOTS"); dir != "" {
		for name, body := range map[string]string{"D-Alma.Info.plist": plist, "D-Alma.nsi": nsi, "d-alma.desktop": desktop} {
			if err = os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
