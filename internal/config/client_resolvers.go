// ==============================================================================
// MasterDnsVPN
// Author: MasterkinG32
// Github: https://github.com/masterking32
// Year: 2026
// ==============================================================================

package config

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultResolverPort    = 53
	maxResolverHosts       = 65536
	AutoRankedHeaderMarker = "# >>> MASTERDNSVPN AUTO-RANKED BEST RESOLVERS (Do not edit this block) <<<"
	AutoRankedFooterMarker = "# <<< END MASTERDNSVPN AUTO-RANKED BEST RESOLVERS >>>"
)

type ResolverAddress struct {
	IP   string
	Port int
}

type resolverTarget struct {
	addr     netip.Addr
	prefix   netip.Prefix
	isPrefix bool
}

func LoadClientResolvers(filename string) ([]ResolverAddress, map[string]int, error) {
	path, err := filepath.Abs(filename)
	if err != nil {
		return nil, nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("resolver file not found: %s", path)
	}
	userLines, rankedLines, err := splitResolverFile(string(data))
	if err != nil {
		return nil, nil, fmt.Errorf("read resolver file %s: %w", path, err)
	}
	endpoints, resolverMap := parseResolverLines(userLines)
	if len(endpoints) == 0 {
		return nil, nil, fmt.Errorf("no valid resolvers found in %s", path)
	}
	ranked, _ := parseResolverLines(rankedLines)
	ordered := filterRankedResolvers(ranked, endpoints)
	seen := make(map[ResolverAddress]struct{}, len(ordered))
	for _, endpoint := range ordered {
		seen[endpoint] = struct{}{}
	}
	for _, endpoint := range endpoints {
		if _, ok := seen[endpoint]; !ok {
			ordered = append(ordered, endpoint)
		}
	}
	return ordered, resolverMap, nil
}

func splitResolverFile(data string) (user, ranked []string, err error) {
	inBlock := false
	for _, line := range strings.Split(data, "\n") {
		switch strings.TrimSpace(line) {
		case AutoRankedHeaderMarker:
			if inBlock {
				return nil, nil, fmt.Errorf("unterminated managed resolver block before nested header")
			}
			inBlock = true
		case AutoRankedFooterMarker:
			if !inBlock {
				return nil, nil, fmt.Errorf("unexpected managed resolver block footer")
			}
			inBlock = false
		default:
			if inBlock {
				ranked = append(ranked, line)
			} else {
				user = append(user, line)
			}
		}
	}
	if inBlock {
		return nil, nil, fmt.Errorf("unterminated managed resolver block: missing footer")
	}
	return user, ranked, nil
}

func parseResolverLines(lines []string) ([]ResolverAddress, map[string]int) {
	endpoints := make([]ResolverAddress, 0, len(lines))
	resolverMap := make(map[string]int, len(lines))
	seenIPs := make(map[string]struct{}, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		target, port, err := parseResolverEntry(line)
		if err != nil {
			continue
		}
		if !target.isPrefix {
			addResolver(&endpoints, resolverMap, seenIPs, target.addr.String(), port)
			continue
		}
		count, ok := usableHostCount(target.prefix)
		if !ok || count > maxResolverHosts {
			continue
		}
		appendPrefixResolvers(&endpoints, resolverMap, seenIPs, target.prefix, port)
	}
	return endpoints, resolverMap
}

func filterRankedResolvers(ranked, configured []ResolverAddress) []ResolverAddress {
	allowed := make(map[ResolverAddress]struct{}, len(configured))
	for _, endpoint := range configured {
		allowed[endpoint] = struct{}{}
	}
	result := make([]ResolverAddress, 0, len(ranked))
	for _, endpoint := range ranked {
		if endpoint.Port == 0 {
			endpoint.Port = defaultResolverPort
		}
		if addr, err := netip.ParseAddr(endpoint.IP); err == nil {
			endpoint.IP = addr.Unmap().String()
		}
		if _, ok := allowed[endpoint]; ok {
			result = append(result, endpoint)
			delete(allowed, endpoint)
		}
	}
	return result
}

func FormatResolverAddressForFile(endpoint ResolverAddress) string {
	if endpoint.IP == "" {
		return ""
	}
	if endpoint.Port == 0 {
		endpoint.Port = defaultResolverPort
	}
	if strings.Contains(endpoint.IP, ":") {
		return fmt.Sprintf("[%s]:%d", endpoint.IP, endpoint.Port)
	}
	if endpoint.Port == defaultResolverPort {
		return endpoint.IP
	}
	return fmt.Sprintf("%s:%d", endpoint.IP, endpoint.Port)
}

// UpdateResolversFileWithRanked atomically updates the managed ranking block,
// preserving user comments, resolver lines, and CIDRs outside the block.
func UpdateResolversFileWithRanked(filePath string, ranked []ResolverAddress) error {
	if strings.TrimSpace(filePath) == "" {
		return nil
	}
	path, err := filepath.Abs(filePath)
	if err != nil {
		return err
	}
	if resolved, e := filepath.EvalSymlinks(path); e == nil {
		path = resolved
	}
	mode := os.FileMode(0o644)
	var userLines []string
	data, err := os.ReadFile(path)
	if err == nil {
		if info, e := os.Stat(path); e == nil {
			mode = info.Mode().Perm()
		}
		userLines, _, err = splitResolverFile(string(data))
		if err != nil {
			return fmt.Errorf("update resolver file %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	configured, _ := parseResolverLines(userLines)
	ranked = filterRankedResolvers(ranked, configured)
	for len(userLines) > 0 && strings.TrimSpace(userLines[0]) == "" {
		userLines = userLines[1:]
	}
	for len(userLines) > 0 && strings.TrimSpace(userLines[len(userLines)-1]) == "" {
		userLines = userLines[:len(userLines)-1]
	}
	var out strings.Builder
	out.WriteString(AutoRankedHeaderMarker + "\n# Last updated: " + time.Now().Format("2006-01-02 15:04:05") + "\n")
	for _, endpoint := range ranked {
		if line := FormatResolverAddressForFile(endpoint); line != "" {
			out.WriteString(line + "\n")
		}
	}
	out.WriteString(AutoRankedFooterMarker + "\n")
	if len(userLines) > 0 {
		out.WriteString("\n")
		for _, line := range userLines {
			out.WriteString(line + "\n")
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp_%d", path, time.Now().UnixNano())
	defer os.Remove(tmp)
	if err := os.WriteFile(tmp, []byte(out.String()), mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// MergeResolverRankedBlock carries an existing managed ranking into newly
// supplied resolver text (for example, when the Android bridge rewrites its
// profile file), retaining only entries still authorized by the user list.
func MergeResolverRankedBlock(resolversText, previousText string) string {
	newUser, _, err := splitResolverFile(resolversText)
	if err != nil {
		return resolversText
	}
	_, oldRanked, err := splitResolverFile(previousText)
	if err != nil || len(oldRanked) == 0 {
		return resolversText
	}
	configured, _ := parseResolverLines(newUser)
	ranked, _ := parseResolverLines(oldRanked)
	ranked = filterRankedResolvers(ranked, configured)
	if len(ranked) == 0 {
		return resolversText
	}
	var out strings.Builder
	out.WriteString(AutoRankedHeaderMarker + "\n")
	for _, endpoint := range ranked {
		out.WriteString(FormatResolverAddressForFile(endpoint) + "\n")
	}
	out.WriteString(AutoRankedFooterMarker + "\n")
	userText := strings.Join(newUser, "\n")
	if strings.TrimSpace(userText) != "" {
		out.WriteString("\n")
		out.WriteString(strings.TrimLeft(userText, "\r\n"))
		if !strings.HasSuffix(userText, "\n") {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func addResolver(endpoints *[]ResolverAddress, resolverMap map[string]int, seenIPs map[string]struct{}, ip string, port int) {
	key := fmt.Sprintf("%s:%d", ip, port)
	if _, exists := seenIPs[key]; exists {
		return
	}
	seenIPs[key] = struct{}{}
	if _, exists := resolverMap[ip]; !exists {
		resolverMap[ip] = port
	}
	*endpoints = append(*endpoints, ResolverAddress{
		IP:   ip,
		Port: port,
	})
}

func appendPrefixResolvers(endpoints *[]ResolverAddress, resolverMap map[string]int, seenIPs map[string]struct{}, prefix netip.Prefix, port int) {
	prefix = prefix.Masked()
	first, last := hostRange(prefix)
	if !first.IsValid() || !last.IsValid() {
		return
	}

	for addr := first; ; addr = addr.Next() {
		addResolver(endpoints, resolverMap, seenIPs, addr.String(), port)
		if addr == last {
			return
		}
	}
}

func parseResolverEntry(line string) (resolverTarget, int, error) {
	text := strings.TrimSpace(line)
	if text == "" {
		return resolverTarget{}, 0, fmt.Errorf("empty resolver entry")
	}

	if target, err := parseBareResolverTarget(text); err == nil {
		return target, defaultResolverPort, nil
	}

	hostPart, portPart, err := splitHostPort(text)
	if err != nil {
		return resolverTarget{}, 0, err
	}

	port, err := strconv.Atoi(portPart)
	if err != nil || port < 1 || port > 65535 {
		return resolverTarget{}, 0, fmt.Errorf("resolver port out of range")
	}

	target, err := parseBareResolverTarget(hostPart)
	if err != nil {
		return resolverTarget{}, 0, err
	}
	return target, port, nil
}

func parseBareResolverTarget(text string) (resolverTarget, error) {
	if strings.Contains(text, "/") {
		prefix, err := netip.ParsePrefix(text)
		if err != nil {
			return resolverTarget{}, fmt.Errorf("invalid resolver subnet")
		}
		return resolverTarget{
			prefix:   prefix.Masked(),
			isPrefix: true,
		}, nil
	}

	addr, err := netip.ParseAddr(text)
	if err != nil {
		return resolverTarget{}, fmt.Errorf("invalid resolver IP")
	}
	return resolverTarget{
		addr: addr.Unmap(),
	}, nil
}

func splitHostPort(text string) (string, string, error) {
	if strings.HasPrefix(text, "[") {
		end := strings.IndexByte(text, ']')
		if end == -1 {
			return "", "", fmt.Errorf("invalid bracketed resolver")
		}

		hostPart := strings.TrimSpace(text[1:end])
		remainder := strings.TrimSpace(text[end+1:])
		if !strings.HasPrefix(remainder, ":") {
			return "", "", fmt.Errorf("invalid resolver entry")
		}

		portPart := strings.TrimSpace(remainder[1:])
		if hostPart == "" || portPart == "" {
			return "", "", fmt.Errorf("invalid resolver entry")
		}
		return hostPart, portPart, nil
	}

	lastColon := strings.LastIndexByte(text, ':')
	if lastColon <= 0 || lastColon == len(text)-1 {
		return "", "", fmt.Errorf("invalid resolver entry")
	}

	hostPart := strings.TrimSpace(text[:lastColon])
	portPart := strings.TrimSpace(text[lastColon+1:])
	if hostPart == "" || portPart == "" {
		return "", "", fmt.Errorf("invalid resolver entry")
	}

	return hostPart, portPart, nil
}

func usableHostCount(prefix netip.Prefix) (int, bool) {
	prefix = prefix.Masked()
	addr := prefix.Addr()

	if addr.Is4() {
		hostBits := 32 - prefix.Bits()
		if hostBits >= 31 {
			if hostBits > 31 {
				return 0, false
			}
			return 2, true
		}

		total := 1 << hostBits
		return total - 2, true
	}

	hostBits := 128 - prefix.Bits()
	if hostBits > 16 {
		return 0, false
	}

	total := 1 << hostBits
	if prefix.Bits() < 127 {
		return total - 1, true
	}
	return total, true
}

func hostRange(prefix netip.Prefix) (netip.Addr, netip.Addr) {
	network := prefix.Addr().Unmap()
	last := prefixLastAddr(prefix)

	if network.Is4() && prefix.Bits() < 31 {
		return network.Next(), prevAddr(last)
	}
	if network.Is6() && prefix.Bits() < 127 {
		return network.Next(), last
	}
	return network, last
}

func prefixLastAddr(prefix netip.Prefix) netip.Addr {
	prefix = prefix.Masked()
	addr := prefix.Addr().Unmap()

	if addr.Is4() {
		b := addr.As4()
		hostBits := 32 - prefix.Bits()
		value := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
		if hostBits > 0 {
			value |= (uint32(1) << hostBits) - 1
		}
		var out [4]byte
		out[0] = byte(value >> 24)
		out[1] = byte(value >> 16)
		out[2] = byte(value >> 8)
		out[3] = byte(value)
		return netip.AddrFrom4(out)
	}

	b := addr.As16()
	hostBits := 128 - prefix.Bits()
	for i := 15; i >= 0 && hostBits > 0; i-- {
		if hostBits >= 8 {
			b[i] = 0xFF
			hostBits -= 8
			continue
		}
		b[i] |= byte((1 << hostBits) - 1)
		hostBits = 0
	}
	return netip.AddrFrom16(b)
}

func prevAddr(addr netip.Addr) netip.Addr {
	addr = addr.Unmap()
	if addr.Is4() {
		b := addr.As4()
		value := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
		value--
		var out [4]byte
		out[0] = byte(value >> 24)
		out[1] = byte(value >> 16)
		out[2] = byte(value >> 8)
		out[3] = byte(value)
		return netip.AddrFrom4(out)
	}

	b := addr.As16()
	for i := 15; i >= 0; i-- {
		if b[i] > 0 {
			b[i]--
			break
		}
		b[i] = 0xFF
	}
	return netip.AddrFrom16(b)
}
