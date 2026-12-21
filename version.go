package main

// Build-time configuration. Every value here is meant to be overridden with
// -ldflags "-X main.<name>=<value>", so a build can be pointed elsewhere without
// touching the code:
//
//	wails build -ldflags "-X main.version=v1.4.0 \
//	  -X main.updatesAPI=https://api.github.com/repos/me/nettools/releases \
//	  -X main.newVersionURL=https://example.com/download/{version}"
//
// Keep these as plain strings: -X only works on string variables.
var (
	// version is the app version, shown next to the name in the title bar.
	// Falls back to a dev marker when built without ldflags. The build workflow
	// rewrites this line to the pushed tag, so a plain `wails build` from main
	// reports the released version too.
	version = "v1.5.0"

	// updatesAPI is the GitHub "releases" endpoint polled to learn about newer
	// versions. The app appends "/latest", so give the collection URL.
	updatesAPI = "https://api.github.com/repos/Kruceo/nettools/releases"

	// newVersionURL is opened when the version label is clicked. {version} is
	// replaced with the newest tag, so it can point at a release page, a site or
	// a download link. Empty means "use the GitHub release page".
	newVersionURL = "https://github.com/Kruceo/nettools/releases/tag/{version}"

	// appName is the product name shown in the title bar.
	appName = "Net Tools"

	// updateCheckMinutes is how often the app re-checks for a newer version.
	// Zero or negative disables periodic checks (the label still shows the
	// version).
	updateCheckMinutes = "360"
)
