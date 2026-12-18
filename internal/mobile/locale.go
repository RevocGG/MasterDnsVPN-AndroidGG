package mobile

import (
	"fmt"
	"strings"
	"sync"
)

const DefaultLanguageTag = "en"

var activeLocale = struct {
	sync.RWMutex
	tag string
}{tag: DefaultLanguageTag}

var supportedLocaleTags = map[string]struct{}{
	"en": {}, "es": {}, "it": {}, "fa": {}, "ru": {}, "zh": {},
}

type LocalizedLogEvent struct {
	ID   string
	Args []string
}

var logEventCatalog = map[string]map[string]string{
	"en": {
		"tunnel.start": "Starting tunnel%s", "tunnel.stop": "Tunnel stopped%s", "session.ready": "Session ready%s", "session.lost": "Session lost%s", "tun.bridge.exited": "TUN bridge exited%s", "engine.raw": "Engine log: %s",
	},
	"es": {
		"tunnel.start": "Iniciando el túnel%s", "tunnel.stop": "Túnel detenido%s", "session.ready": "Sesión lista%s", "session.lost": "Sesión perdida%s", "tun.bridge.exited": "El puente TUN se detuvo%s", "engine.raw": "Registro del motor: %s",
	},
	"it": {
		"tunnel.start": "Avvio del tunnel%s", "tunnel.stop": "Tunnel arrestato%s", "session.ready": "Sessione pronta%s", "session.lost": "Sessione persa%s", "tun.bridge.exited": "Il bridge TUN è terminato%s", "engine.raw": "Log del motore: %s",
	},
	"fa": {
		"tunnel.start": "در حال شروع تونل%s", "tunnel.stop": "تونل متوقف شد%s", "session.ready": "نشست آماده است%s", "session.lost": "نشست قطع شد%s", "tun.bridge.exited": "پل TUN متوقف شد%s", "engine.raw": "گزارش موتور: %s",
	},
	"ru": {
		"tunnel.start": "Запуск туннеля%s", "tunnel.stop": "Туннель остановлен%s", "session.ready": "Сеанс готов%s", "session.lost": "Сеанс потерян%s", "tun.bridge.exited": "Мост TUN остановлен%s", "engine.raw": "Журнал движка: %s",
	},
	"zh": {
		"tunnel.start": "正在启动隧道%s", "tunnel.stop": "隧道已停止%s", "session.ready": "会话已就绪%s", "session.lost": "会话已断开%s", "tun.bridge.exited": "TUN 桥接已退出%s", "engine.raw": "引擎日志：%s",
	},
}

func NormalizeLanguageTag(tag string) string {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" {
		return DefaultLanguageTag
	}
	base := strings.SplitN(tag, "-", 2)[0]
	base = strings.SplitN(base, "_", 2)[0]
	if _, ok := supportedLocaleTags[base]; ok {
		return base
	}
	return DefaultLanguageTag
}

func SetLanguageTag(tag string) {
	activeLocale.Lock()
	activeLocale.tag = NormalizeLanguageTag(tag)
	activeLocale.Unlock()
}

func CurrentLanguageTag() string {
	activeLocale.RLock()
	defer activeLocale.RUnlock()
	return activeLocale.tag
}

func LocalizeLogMessage(message string) string {
	event := classifyLogEvent(message)
	return LocalizeLogEvent(event, message)
}

func classifyLogEvent(message string) LocalizedLogEvent {
	for _, candidate := range []struct{ prefix, id string }{
		{"Starting tunnel", "tunnel.start"}, {"Tunnel stopped", "tunnel.stop"},
		{"Session ready", "session.ready"}, {"Session lost", "session.lost"}, {"tun bridge exited", "tun.bridge.exited"},
	} {
		if strings.HasPrefix(message, candidate.prefix) {
			return LocalizedLogEvent{ID: candidate.id, Args: []string{strings.TrimPrefix(message, candidate.prefix)}}
		}
	}
	return LocalizedLogEvent{ID: "engine.raw", Args: []string{message}}
}

// LocalizeLogEvent renders a stable event ID and structured arguments. Unknown
// core messages cross the same boundary as engine.raw; their technical payload
// is retained verbatim as an argument and is not represented as translated.
func LocalizeLogEvent(event LocalizedLogEvent, original string) string {
	tag := CurrentLanguageTag()
	if tag == DefaultLanguageTag {
		return original
	}
	catalog, ok := logEventCatalog[tag]
	if !ok {
		catalog = logEventCatalog[DefaultLanguageTag]
	}
	template, ok := catalog[event.ID]
	if !ok {
		template = catalog["engine.raw"]
		event = LocalizedLogEvent{ID: "engine.raw", Args: []string{original}}
	}
	if len(event.Args) == 0 {
		return template
	}
	if len(event.Args) == 1 {
		return fmt.Sprintf(template, event.Args[0])
	}
	args := make([]any, len(event.Args))
	for i, arg := range event.Args {
		args[i] = arg
	}
	return fmt.Sprintf(template, args...)
}

func LogEventCatalogCoverage() error {
	for tag := range supportedLocaleTags {
		catalog, ok := logEventCatalog[tag]
		if !ok {
			return fmt.Errorf("missing log catalog for locale %s", tag)
		}
		for id := range logEventCatalog[DefaultLanguageTag] {
			if _, ok := catalog[id]; !ok {
				return fmt.Errorf("locale %s missing log event %s", tag, id)
			}
		}
	}
	return nil
}
