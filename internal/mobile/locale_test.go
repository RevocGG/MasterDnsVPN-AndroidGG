package mobile

import (
	"strings"
	"testing"
)

func TestNormalizeLanguageTag(t *testing.T) {
	SetLanguageTag(DefaultLanguageTag)
	tests := map[string]string{
		"en-US": "en",
		"es_MX": "es",
		"fa-IR": "fa",
		"it-IT": "it",
		"ru-RU": "ru",
		"zh-CN": "zh",
		"de-DE": "en",
		"":      "en",
	}
	for input, want := range tests {
		if got := NormalizeLanguageTag(input); got != want {
			t.Fatalf("NormalizeLanguageTag(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestLocalizeLogMessageRuntimeSwitch(t *testing.T) {
	SetLanguageTag("en")
	if got := LocalizeLogMessage("Starting tunnel: profile"); got != "Starting tunnel: profile" {
		t.Fatalf("English message changed: %q", got)
	}

	SetLanguageTag("zh-CN")
	if got := LocalizeLogMessage("Starting tunnel: profile"); got != "正在启动隧道: profile" {
		t.Fatalf("Chinese message = %q", got)
	}

	SetLanguageTag("fa-IR")
	if got := LocalizeLogMessage("Starting tunnel: profile"); got != "در حال شروع تونل: profile" {
		t.Fatalf("Persian message = %q", got)
	}

	SetLanguageTag("de")
	if got := LocalizeLogMessage("Starting tunnel: profile"); got != "Starting tunnel: profile" {
		t.Fatalf("fallback message = %q", got)
	}
}

func TestLogEventCatalogCoverageAndUnknownBoundary(t *testing.T) {
	if err := LogEventCatalogCoverage(); err != nil {
		t.Fatal(err)
	}
	SetLanguageTag("en")
	original := "resolver probe completed: 8.8.8.8"
	event := classifyLogEvent(original)
	if event.ID != "engine.raw" || len(event.Args) != 1 || event.Args[0] != original {
		t.Fatalf("unknown message was not structured at boundary: %#v", event)
	}
	SetLanguageTag("it-IT")
	localized := LocalizeLogEvent(event, original)
	if !strings.HasPrefix(localized, "Log del motore:") || !strings.Contains(localized, original) {
		t.Fatalf("uncatalogued event was silently passed through: %q", localized)
	}
	SetLanguageTag("zh-CN")
	if got := LocalizeLogEvent(event, original); !strings.HasPrefix(got, "引擎日志：") {
		t.Fatalf("runtime locale change not applied: %q", got)
	}
	SetLanguageTag("en")
}

func TestAppForwardingBoundaryAttachesEventIDAndUsesCurrentLanguage(t *testing.T) {
	var got LogEntry
	SetLogCallback(func(entry LogEntry){got=entry})
	defer SetLogCallback(nil)
	SetLanguageTag("es")
	deliverLogEntry(LogEntry{Level:LogLevelWarn,Message:"resolver path failed: timeout"})
	if got.EventID!="engine.raw"||len(got.Args)!=1||!strings.HasPrefix(got.Message,"Registro del motor:"){t.Fatalf("unexpected app-forwarded event: %+v",got)}
	SetLanguageTag("zh")
	deliverLogEntry(LogEntry{Level:LogLevelInfo,Message:"Session ready: 4"})
	if got.EventID!="session.ready"||!strings.HasPrefix(got.Message,"会话已就绪"){t.Fatalf("language switch did not affect subsequent event: %+v",got)}
	SetLanguageTag("en")
}
