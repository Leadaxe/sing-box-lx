package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	_ "github.com/sagernet/gomobile"
	"github.com/sagernet/sing-box/cmd/internal/build_shared"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/rw"
	"github.com/sagernet/sing/common/shell"
)

var (
	debugEnabled bool
	target       string
	platform     string
	// withTailscale bool
)

func init() {
	flag.BoolVar(&debugEnabled, "debug", false, "enable debug")
	flag.StringVar(&target, "target", "android", "target platform")
	flag.StringVar(&platform, "platform", "", "specify platform")
	// flag.BoolVar(&withTailscale, "with-tailscale", false, "build tailscale for iOS and tvOS")
}

func main() {
	flag.Parse()

	build_shared.FindMobile()

	switch target {
	case "android":
		buildAndroid()
	case "apple":
		buildApple()
	}
}

var (
	sharedFlags []string
	debugFlags  []string
	sharedTags  []string
	darwinTags  []string
	// memcTags    []string
	notMemcTags []string
	debugTags   []string
)

func init() {
	sharedFlags = append(sharedFlags, "-trimpath")
	sharedFlags = append(sharedFlags, "-buildvcs=false")
	currentTag, err := build_shared.ReadTag()
	if err != nil {
		currentTag = "unknown"
	}
	sharedFlags = append(sharedFlags, "-ldflags", build_shared.LinkerFlags(currentTag, false))
	debugFlags = append(debugFlags, "-ldflags", build_shared.LinkerFlags(currentTag, true))

	// lx: with_usbip is intentionally omitted from the AAR — USB/IP is a server-side
	// service Android client configs never reference (a missing tag only yields a
	// stub-registration error if a config uses it, which lx configs won't). The
	// desktop/CLI LX_TAGS (Makefile.lx) do carry it since 1.15. with_gvisor is gone
	// upstream (1.15 runs every stack on sing-tun's own TCP/IP stack).
	// lx: with_clash_api is intentionally omitted — LxBox manages the core over the
	// native libbox CommandClient (group/url-test/select/connections streams), so the
	// Clash REST API is dead weight on the client. Without the tag a config referencing
	// experimental.clash_api fails fast with "clash api is not included in this build,
	// rebuild with -tags with_clash_api" (no silent fallback). lx configs won't.
	sharedTags = append(sharedTags, "with_quic", "with_wireguard", "with_utls", "with_naive_outbound", "badlinkname", "tfogo_checklinkname0")
	// lx:begin awg,xhttp
	// Promote the two downstream features into the Android AAR. They flow into both
	// the main (SDK23) and legacy (SDK21) variants, since legacy derives from
	// sharedTags via filterTags() in buildAndroid(). Without these tags libbox
	// rejects any wireguard-with-AWG or xhttp config at runtime ("support not built").
	sharedTags = append(sharedTags, "with_xhttp", "with_awg")
	// lx:end awg,xhttp
	// lx:begin lx_command
	// SPEC 014 — bake the libbox command-protocol extensions (URLTestOutbound, GetRules)
	// into the AAR. Without the tag the generated RPCs are still registered but the
	// daemon answers codes.Unimplemented (started_service_command_lx_stub.go), so LxBox's
	// per-node delay test and rule-table screen would fail. CONSTITUTION §3.6 pt.6.
	sharedTags = append(sharedTags, "with_lx_command")
	// lx:end lx_command
	// lx:begin chain
	// SPEC 073: outbound `chain` (виртуальная цепочка групп/узлов) — без тега
	// `type: chain` отвергается на чтении конфига.
	sharedTags = append(sharedTags, "with_lx_chain")
	// lx:end chain
	// lx:begin idle-suspend
	// SPEC 020 — idle-suspend of unreachable+idle WG/AWG endpoints (device.Down),
	// a MOBILE-ONLY power/RAM feature: it frees the recv-worker bufsArrs, which are
	// ~8 MB each only where BatchSize=128 (Android/Linux). It ships in the AAR so a
	// LxBox config carrying lx.wg.idle.suspend (SPEC 098; route.lx_idle_suspend was
	// removed 2026-11-02) works; without the tag the core rejects any lx.wg.idle key at
	// start ("rebuild with -tags with_lx_idle_suspend"), so
	// the desktop/CLI LX_TAGS (Makefile.lx) deliberately OMIT it. On iOS BatchSize=1
	// makes bufsArrs tiny, so the tag is neutral there (harmless if the AAR path is
	// later reused for a Darwin mobile target); it is off unless the config sets the
	// option anyway. Verified on-device: 8 endpoints suspended → 134 MB freed.
	sharedTags = append(sharedTags, "with_lx_idle_suspend")
	// lx:end idle-suspend
	// lx:begin openvpn
	// OpenVPN / OpenConnect as client protocols (owner decision, 2026-08-05). Both
	// arrived with the 235-commit upstream merge (SPEC 051). Each tag gates one
	// package holding client AND server behind the same build tag — upstream does
	// not split them — so shipping the client ships the server side as well; that
	// is accepted here rather than carrying a downstream split. They register as
	// endpoint + DNS transport, so a config referencing them now resolves instead
	// of failing with "not included in this build". Kept in sync with the
	// desktop/CLI set in Makefile.lx — unlike with_clash_api, this pair does NOT
	// diverge between the two builds. IKEv2 (upstream 1.15.0-beta.1, added with the
	// sync of 2026-12-12) has the same shape: client and server endpoint plus a
	// DNS transport in one package.
	sharedTags = append(sharedTags, "with_openvpn", "with_openconnect", "with_ikev2")
	// lx:end openvpn
	// lx:begin trusttunnel
	// TrustTunnel outbound + inbound (SPEC 133/134, FEATURE 018) in the AAR — owner
	// decision 2026-11-05, reversing the 2026-10-16 "desktop and router only" one:
	// LxBox receives trusttunnel nodes (tt:// links) and the core must resolve
	// `type: trusttunnel` instead of failing with "not included in this build".
	// Pure Go (H2/H3 over the existing TLS and quic stacks), no extra dependency.
	// The AAR now matches the desktop LX_TAGS set (Makefile.lx) for this tag too.
	sharedTags = append(sharedTags, "with_trusttunnel")
	// lx:end trusttunnel
	// lx:begin impair
	// The `impair` test outbound (SPEC 164, FEATURE 020) in the AAR as in the
	// desktop LX_TAGS — owner decision 2026-11-25: a degraded link on a phone
	// without root. Pure Go, no dependency, inert unless a config declares it.
	sharedTags = append(sharedTags, "with_lx_impair")
	// lx:end impair
	darwinTags = append(darwinTags, "with_dhcp", "grpcnotrace")
	// memcTags = append(memcTags, "with_tailscale")
	// lx:begin tailscale
	// Tailscale ships in the libbox AAR (owner decision, 2026-09-14, LxBox contract
	// ## 13 / D-103): LxBox receives tailscale nodes from the launcher, so the endpoint,
	// DNS transport and DERP service have to be present at runtime. This is upstream's
	// mobile tag set unchanged: with_tailscale plus the ts_omit_* trims (logtail, ssh,
	// drive, taildrop, webclient, doctor, capture, kube, aws, synology, bird), which
	// strip client features a VPN app never calls. ts_omit_taildrop is a no-op: the
	// sagernet/tailscale fork has no feature/taildrop package, and sing-box implements
	// Taildrop itself in protocol/tailscale/taildrop.go, so the AAR carries it (libbox.so
	// with and without the tag differ only in the embedded tag string, measured
	// 2026-11-02). Tailscale is the single largest
	// dependency in the APK; the size cost is accepted. The AAR now matches the desktop
	// LX_TAGS set (Makefile.lx), which carries with_tailscale since 2026-09-04.
	sharedTags = append(sharedTags, "with_tailscale", "ts_omit_logtail", "ts_omit_ssh", "ts_omit_drive", "ts_omit_taildrop", "ts_omit_webclient", "ts_omit_doctor", "ts_omit_capture", "ts_omit_kube", "ts_omit_aws", "ts_omit_synology", "ts_omit_bird")
	// lx:end tailscale
	notMemcTags = append(notMemcTags, "with_low_memory")
	debugTags = append(debugTags, "debug")
}

type AndroidBuildConfig struct {
	AndroidAPI int
	OutputName string
	Tags       []string
}

func filterTags(tags []string, exclude ...string) []string {
	excludeMap := make(map[string]bool)
	for _, tag := range exclude {
		excludeMap[tag] = true
	}
	var result []string
	for _, tag := range tags {
		if !excludeMap[tag] {
			result = append(result, tag)
		}
	}
	return result
}

func checkJavaVersion() {
	var javaPath string
	javaHome := os.Getenv("JAVA_HOME")
	if javaHome == "" {
		javaPath = "java"
	} else {
		javaPath = filepath.Join(javaHome, "bin", "java")
	}

	javaVersion, err := shell.Exec(javaPath, "--version").ReadOutput()
	if err != nil {
		log.Fatal(E.Cause(err, "check java version"))
	}
	if !strings.Contains(javaVersion, "openjdk 17") {
		log.Fatal("java version should be openjdk 17")
	}
}

func getAndroidBindTarget() string {
	if platform != "" {
		return platform
	} else if debugEnabled {
		return "android/arm64"
	}
	return "android"
}

func buildAndroidVariant(config AndroidBuildConfig, bindTarget string) {
	args := []string{
		"bind",
		"-v",
		"-o", config.OutputName,
		"-target", bindTarget,
		"-androidapi", strconv.Itoa(config.AndroidAPI),
		"-javapkg=io.nekohasekai",
		"-libname=box",
	}

	if !debugEnabled {
		args = append(args, sharedFlags...)
	} else {
		args = append(args, debugFlags...)
	}

	args = append(args, "-tags", strings.Join(config.Tags, ","))
	args = append(args, "./experimental/libbox")

	command := exec.Command(build_shared.GoBinPath+"/gomobile", args...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	err := command.Run()
	if err != nil {
		log.Fatal(err)
	}

	copyPath := filepath.Join("..", "sing-box-for-android", "app", "libs")
	if rw.IsDir(copyPath) {
		copyPath, _ = filepath.Abs(copyPath)
		err = rw.CopyFile(config.OutputName, filepath.Join(copyPath, config.OutputName))
		if err != nil {
			log.Fatal(err)
		}
		log.Info("copied ", config.OutputName, " to ", copyPath)
	}
}

func buildAndroid() {
	build_shared.FindSDK()
	checkJavaVersion()

	bindTarget := getAndroidBindTarget()

	// Build main variant (SDK 24)
	mainTags := append([]string{}, sharedTags...)
	// mainTags = append(mainTags, memcTags...)
	if debugEnabled {
		mainTags = append(mainTags, debugTags...)
	}
	buildAndroidVariant(AndroidBuildConfig{
		AndroidAPI: 24,
		OutputName: "libbox.aar",
		Tags:       mainTags,
	}, bindTarget)

	// Build legacy variant (SDK 21, no naive outbound)
	legacyTags := filterTags(sharedTags, "with_naive_outbound")
	// legacyTags = append(legacyTags, memcTags...)
	if debugEnabled {
		legacyTags = append(legacyTags, debugTags...)
	}
	buildAndroidVariant(AndroidBuildConfig{
		AndroidAPI: 21,
		OutputName: "libbox-legacy.aar",
		Tags:       legacyTags,
	}, bindTarget)
}

func buildApple() {
	var bindTarget string
	if platform != "" {
		bindTarget = platform
	} else if debugEnabled {
		bindTarget = "ios"
	} else {
		bindTarget = "ios,iossimulator,tvos,tvossimulator,macos"
	}

	args := []string{
		"bind",
		"-v",
		"-target", bindTarget,
		"-libname=box",
		"-tags-not-macos=with_low_memory",
		"-iosversion=15.0",
		"-macosversion=13.0",
		"-tvosversion=17.0",
	}
	//if !withTailscale {
	//	args = append(args, "-tags-macos="+strings.Join(memcTags, ","))
	//}

	if !debugEnabled {
		args = append(args, sharedFlags...)
	} else {
		args = append(args, debugFlags...)
	}

	tags := append(sharedTags, darwinTags...)
	//if withTailscale {
	//	tags = append(tags, memcTags...)
	//}
	if debugEnabled {
		tags = append(tags, debugTags...)
	}

	args = append(args, "-tags", strings.Join(tags, ","))
	args = append(args, "./experimental/libbox")

	command := exec.Command(build_shared.GoBinPath+"/gomobile", args...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	err := command.Run()
	if err != nil {
		log.Fatal(err)
	}

	copyPath := filepath.Join("..", "sing-box-for-apple")
	if rw.IsDir(copyPath) {
		targetDir := filepath.Join(copyPath, "Libbox.xcframework")
		targetDir, _ = filepath.Abs(targetDir)
		os.RemoveAll(targetDir)
		os.Rename("Libbox.xcframework", targetDir)
		log.Info("copied to ", targetDir)
	}
}
