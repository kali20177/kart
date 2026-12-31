package app_test

import (
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	kartapp "github.com/kali20177/kart/native/internal/app"
	kartui "github.com/kali20177/kart/native/internal/ui"
)

// releaseManifest mirrors the viva.toml keys the release packages depend on.
// `go tool viva package` reads this same file for all three targets, so a
// regression here ships a mislabelled, unidentified or iconless package.
type releaseManifest struct {
	App struct {
		Name       string   `toml:"name"`
		ID         string   `toml:"id"`
		Version    string   `toml:"version"`
		Executable string   `toml:"executable"`
		Package    string   `toml:"package"`
		Icon       string   `toml:"icon"`
		Languages  []string `toml:"languages"`
	} `toml:"app"`
	Build struct {
		Out string `toml:"out"`
	} `toml:"build"`
	Mac struct {
		MinSystem string `toml:"min_system"`
		Category  string `toml:"category"`
		Copyright string `toml:"copyright"`
	} `toml:"mac"`
	Windows struct {
		Publisher string `toml:"publisher"`
		Scope     string `toml:"scope"`
		URL       string `toml:"url"`
	} `toml:"windows"`
	Linux struct {
		Category   string   `toml:"category"`
		Comment    string   `toml:"comment"`
		Maintainer string   `toml:"maintainer"`
		Homepage   string   `toml:"homepage"`
		Depends    []string `toml:"depends"`
		Keywords   []string `toml:"keywords"`
		// Locales are validated by viva itself; the test only accepts them.
		Locales map[string]map[string]any `toml:"locales"`
	} `toml:"linux"`
}

func loadReleaseManifest(t *testing.T) (releaseManifest, string) {
	t.Helper()
	dir := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(dir, "viva.toml"))
	if err != nil {
		t.Fatalf("read viva.toml: %v", err)
	}
	var manifest releaseManifest
	decoder := toml.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		t.Fatalf("viva.toml does not decode: %v", err)
	}
	return manifest, dir
}

// TestReleaseManifest pins the identity, minimum platforms and Linux
// dependencies that ticket 07 promises for the unsigned packages.
func TestReleaseManifest(t *testing.T) {
	manifest, _ := loadReleaseManifest(t)

	if manifest.App.Name != "KART" {
		t.Errorf("app.name = %q, want KART", manifest.App.Name)
	}
	if manifest.App.ID != "dev.kart.native" {
		t.Errorf("app.id = %q, want dev.kart.native (the new app's own identifier, not the Electron one)", manifest.App.ID)
	}
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$`).MatchString(manifest.App.Version) {
		t.Errorf("app.version = %q, want a numeric release version", manifest.App.Version)
	}
	if manifest.App.Executable != "kart" {
		t.Errorf("app.executable = %q, want kart", manifest.App.Executable)
	}
	if manifest.App.Package != "./cmd/kart" {
		t.Errorf("app.package = %q, want ./cmd/kart", manifest.App.Package)
	}
	hasLanguage := func(want string) bool {
		for _, language := range manifest.App.Languages {
			if language == want {
				return true
			}
		}
		return false
	}
	if !hasLanguage("zh-Hans") || !hasLanguage("en") {
		t.Errorf("app.languages = %v, want zh-Hans and en so system panels use the user's language", manifest.App.Languages)
	}
}

// TestReleaseIcon checks the icon every target is built from: a square PNG
// of at least 1024 px, the size Viva recommends for a sharp .icns/.ico.
func TestReleaseIcon(t *testing.T) {
	manifest, dir := loadReleaseManifest(t)
	if manifest.App.Icon == "" {
		t.Fatal("app.icon is empty: viva package would build iconless packages")
	}
	path := filepath.Join(dir, filepath.FromSlash(manifest.App.Icon))
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open app.icon %q: %v", manifest.App.Icon, err)
	}
	defer file.Close()
	config, err := png.DecodeConfig(file)
	if err != nil {
		t.Fatalf("app.icon %q is not a PNG: %v", manifest.App.Icon, err)
	}
	if config.Width != config.Height {
		t.Errorf("app.icon is %dx%d, want a square", config.Width, config.Height)
	}
	if config.Width < 1024 {
		t.Errorf("app.icon is %d px, want at least 1024 px", config.Width)
	}
}

// TestMinimumPlatforms pins the supported targets from the spec: macOS 12+
// arm64, Windows 10/11 x64 and Ubuntu amd64. viva.toml can state the macOS
// floor; the other targets' minimums are enforced by their build hosts and CI.
func TestMinimumPlatforms(t *testing.T) {
	manifest, _ := loadReleaseManifest(t)
	if manifest.Mac.MinSystem != "12.0" {
		t.Errorf("mac.min_system = %q, want 12.0", manifest.Mac.MinSystem)
	}
	if manifest.Mac.Category != "public.app-category.developer-tools" {
		t.Errorf("mac.category = %q, want public.app-category.developer-tools", manifest.Mac.Category)
	}
	if strings.TrimSpace(manifest.Mac.Copyright) == "" {
		t.Error("mac.copyright is empty: the About box and Info.plist would have no copyright")
	}
	if strings.TrimSpace(manifest.Windows.Publisher) == "" {
		t.Error("windows.publisher is empty: the NSIS installer's Add/Remove Programs entry would have no publisher")
	}
	if scope := manifest.Windows.Scope; scope != "user" && scope != "machine" {
		t.Errorf("windows.scope = %q, want user or machine", scope)
	}
	if !strings.HasPrefix(manifest.Windows.URL, "https://") {
		t.Errorf("windows.url = %q, want an https address", manifest.Windows.URL)
	}
}

// TestLinuxPackageMetadata pins what the deb's control and desktop entry say.
func TestLinuxPackageMetadata(t *testing.T) {
	manifest, _ := loadReleaseManifest(t)
	if manifest.Linux.Category != "Development" {
		t.Errorf("linux.category = %q, want Development (a freedesktop main category)", manifest.Linux.Category)
	}
	if strings.TrimSpace(manifest.Linux.Comment) == "" {
		t.Error("linux.comment is empty: the menu entry would have no description")
	}
	if !regexp.MustCompile(`^.+ <[^<>\s@]+@[^<>\s@]+>$`).MatchString(manifest.Linux.Maintainer) {
		t.Errorf("linux.maintainer = %q, want Name <email> as Debian requires", manifest.Linux.Maintainer)
	}
	if !strings.HasPrefix(manifest.Linux.Homepage, "https://") {
		t.Errorf("linux.homepage = %q, want an https address", manifest.Linux.Homepage)
	}
	// File dialogs and notifications go through the desktop portal or
	// notification service first; on a minimal session Viva falls back to
	// zenity/kdialog and notify-send. Declaring an alternative for the file
	// dialog guarantees a fallback is installed even where the portal is absent.
	foundDialog := false
	for _, dependency := range manifest.Linux.Depends {
		if dependency == "zenity | kdialog" {
			foundDialog = true
		}
	}
	if !foundDialog {
		t.Errorf("linux.depends = %v, want zenity | kdialog so file dialogs work without a portal", manifest.Linux.Depends)
	}
}

// TestWindowSizeBaseline pins the window geometry the performance ticket
// reports: the default 720x560 content size and the 520x420 minimum handed to
// the window backend. OS-level enforcement of the minimum is not asserted
// here (it needs a UI-automation check on a real desktop).
func TestWindowSizeBaseline(t *testing.T) {
	shell := kartui.NewShell()
	defer shell.Close()
	config := kartapp.NewConfig(shell)
	if config.Width != 720 || config.Height != 560 {
		t.Errorf("default window size = %vx%v, want 720x560", config.Width, config.Height)
	}
	if config.MinWidth != 520 || config.MinHeight != 420 {
		t.Errorf("minimum window size = %vx%v, want 520x420", config.MinWidth, config.MinHeight)
	}
}

// TestMacOSPackageAdHocSignsFinalBundle pins the order that makes the
// quarantine dialog actionable on a Mac without a developer certificate.
// `viva package --format app --no-sign` leaves a linker-signed executable
// whose bundle signature macOS reports as damaged once LICENSE and the
// notices are injected. The package script must therefore re-sign the final
// bundle ad hoc (not with a developer certificate) after injecting the
// notices and before hdiutil builds the DMG from it. The signature is local
// only: Gatekeeper still asks the user to approve the first launch.
func TestMacOSPackageAdHocSignsFinalBundle(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "scripts", name))
		if err != nil {
			t.Fatalf("read scripts/%s: %v", name, err)
		}
		return string(data)
	}

	lib := read("package-lib.sh")
	for _, want := range []string{
		"package_sign_adhoc_app()",
		`codesign --force --timestamp=none --options runtime --sign - "$app"`,
		`codesign --verify --deep --strict "$app"`,
	} {
		if !strings.Contains(lib, want) {
			t.Errorf("package-lib.sh does not contain %q; ad-hoc signing must use the same flags Viva uses for --sign-identity -", want)
		}
	}

	macos := read("package-macos.sh")
	inject := strings.Index(macos, "inject-app")
	sign := strings.Index(macos, `package_sign_adhoc_app "$APP"`)
	dmg := strings.Index(macos, "hdiutil create")
	if sign < 0 {
		t.Fatal("package-macos.sh never calls package_sign_adhoc_app: the DMG would hold a bundle macOS reports as damaged")
	}
	if inject < 0 || sign < inject {
		t.Errorf("ad-hoc signing (offset %d) must come after notice injection (offset %d), otherwise the signature does not seal the injected resources", sign, inject)
	}
	if dmg < 0 || sign > dmg {
		t.Errorf("ad-hoc signing (offset %d) must come before hdiutil create (offset %d) so the DMG contains the signed bundle", sign, dmg)
	}
	if !strings.Contains(macos, `"signing": "ad-hoc"`) {
		t.Error(`package-macos.sh manifest does not record "signing": "ad-hoc"; "signed" stays false because no developer certificate is used`)
	}
}
