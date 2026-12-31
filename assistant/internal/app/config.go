package app

// Config centralizes runtime endpoints and working-directory file paths.
type Config struct {
	APIBase          string
	DataDir          string
	KeyFile          string
	TTSURLFile       string
	HistoryURLFile   string
	NASCertFile      string
	NASKeyFile       string
	HistoryOutboxDir string
	AmapKeyFile      string
	MemoryFile       string
	RoleFile         string
	SpeechCacheDir   string
	FarewellFile     string
	WakeLog          string
}

func defaultConfig() Config {
	return Config{
		APIBase:          host,
		DataDir:          ".",
		KeyFile:          "key",
		TTSURLFile:       "tts-url",
		HistoryURLFile:   "history-url",
		NASCertFile:      "nas.pem",
		NASKeyFile:       "history-key",
		HistoryOutboxDir: "history-outbox",
		AmapKeyFile:      "amap.key",
		MemoryFile:       "memory.json",
		RoleFile:         "role.json",
		SpeechCacheDir:   "speech-cache",
		FarewellFile:     farewellFile,
		WakeLog:          wakeLog,
	}
}
