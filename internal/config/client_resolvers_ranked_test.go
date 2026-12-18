package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadClientResolversUsesAuthorizedManagedOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client_resolvers.txt")
	contents := AutoRankedHeaderMarker + "\n8.8.8.8\n1.1.1.1\n4.4.4.4\n" + AutoRankedFooterMarker + "\n# retain me\n1.1.1.1\n8.8.8.8\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _, err := LoadClientResolvers(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"8.8.8.8", "1.1.1.1"}
	if len(got) != len(want) {
		t.Fatalf("len=%d, want %d: %#v", len(got), len(want), got)
	}
	for i, ip := range want {
		if got[i].IP != ip {
			t.Fatalf("index %d=%s, want %s", i, got[i].IP, ip)
		}
	}
}

func TestUpdateResolversFileWithRankedPreservesUserContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "client_resolvers.txt")
	original := "# custom header\n1.1.1.1\n192.0.2.0/30:5300\n# custom footer\n"
	if err := os.WriteFile(path, []byte(original), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := UpdateResolversFileWithRanked(path, []ResolverAddress{{IP: "1.1.1.1", Port: 53}, {IP: "203.0.113.1", Port: 53}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, AutoRankedHeaderMarker) || !strings.Contains(text, "# custom header") || !strings.Contains(text, "192.0.2.0/30:5300") || !strings.Contains(text, "# custom footer") {
		t.Fatalf("managed update lost user content: %s", text)
	}
	if strings.Contains(text, "203.0.113.1") {
		t.Fatalf("unauthorized endpoint was persisted: %s", text)
	}
}

func TestMergeResolverRankedBlockRetainsOnlyCurrentResolvers(t *testing.T) {
	previous := AutoRankedHeaderMarker + "\n8.8.8.8\n1.1.1.1\n" + AutoRankedFooterMarker + "\n# original\n1.1.1.1\n8.8.8.8\n"
	merged := MergeResolverRankedBlock("# new\n1.1.1.1\n9.9.9.9\n", previous)
	if !strings.Contains(merged, AutoRankedHeaderMarker) || !strings.Contains(merged, "1.1.1.1") {
		t.Fatalf("ranked block was not merged: %s", merged)
	}
	if strings.Contains(merged, "8.8.8.8") {
		t.Fatalf("removed resolver survived managed ranking: %s", merged)
	}
	if !strings.Contains(merged, "# new") || !strings.Contains(merged, "9.9.9.9") {
		t.Fatalf("new user config was not preserved: %s", merged)
	}
}

func TestRankedResolverAuthorityIncludesPort(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"client_resolvers.txt")
	text:=AutoRankedHeaderMarker+"\n1.1.1.1:5400\n1.1.1.1:5300\n"+AutoRankedFooterMarker+"\n1.1.1.1:5300\n1.1.1.1:5400\n"
	if err:=os.WriteFile(path,[]byte(text),0o600);err!=nil{t.Fatal(err)}
	got,_,err:=LoadClientResolvers(path);if err!=nil{t.Fatal(err)}
	if len(got)!=2||got[0].Port!=5400||got[1].Port!=5300{t.Fatalf("ranked endpoint/port order not preserved: %#v",got)}
}
