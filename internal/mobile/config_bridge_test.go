package mobile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"masterdnsvpn-go/internal/config"
)

func TestWriteConfigFilesPreservesAuthorizedRankedWarmStart(t *testing.T) {
	dir:=t.TempDir()
	cfg:=NewDefaultMobileClientConfig()
	cfg.Domains="t.example"
	cfg.EncryptionKey="test-key"
	if err:=WriteConfigFiles(cfg,"1.1.1.1\n8.8.8.8\n",dir);err!=nil{t.Fatal(err)}
	resolverPath:=filepath.Join(dir,"client_resolvers.txt")
	if err:=config.UpdateResolversFileWithRanked(resolverPath,[]config.ResolverAddress{{IP:"8.8.8.8",Port:53},{IP:"1.1.1.1",Port:53}});err!=nil{t.Fatal(err)}
	if err:=WriteConfigFiles(cfg,"8.8.8.8\n1.1.1.1\n",dir);err!=nil{t.Fatal(err)}
	data,err:=os.ReadFile(resolverPath);if err!=nil{t.Fatal(err)}
	text:=string(data)
	if !strings.Contains(text,config.AutoRankedHeaderMarker){t.Fatalf("mobile config rewrite lost managed rank block: %s",text)}
	ordered,_,err:=config.LoadClientResolvers(resolverPath);if err!=nil{t.Fatal(err)}
	if len(ordered)<2||ordered[0].IP!="8.8.8.8"||ordered[1].IP!="1.1.1.1"{t.Fatalf("warm-start order not retained: %#v",ordered)}
	loaded,err:=config.LoadClientConfig(filepath.Join(dir,"client_config.toml"));if err!=nil{t.Fatal(err)}
	if loaded.RecheckInactiveIntervalSeconds!=cfg.RecheckInactiveIntervalSeconds||loaded.RecheckBatchSize!=cfg.RecheckBatchSize||loaded.AutoDisableMinObservations!=cfg.AutoDisableMinObservations||loaded.MaxActiveResolvers!=cfg.MaxActiveResolvers||loaded.MicroBurstPacketCount!=cfg.MicroBurstPacketCount||loaded.EffectiveTXChannelSize()!=cfg.TXChannelSize {t.Fatalf("mobile config values were not preserved through TOML: %+v",loaded)}
}