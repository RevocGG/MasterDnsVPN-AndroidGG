package client

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestRuntimeStatsReflectPoolAndCanonicalEvaluation(t *testing.T) {
	p:=NewResolverPool(1,nil)
	p.SetConnections([]*Connection{{Key:"a",Resolver:"1.1.1.1",ResolverPort:53,ResolverLabel:"1.1.1.1:53"},{Key:"b",Resolver:"8.8.8.8",ResolverPort:53,ResolverLabel:"8.8.8.8:53"}})
	lease,ok:=p.AcquireCandidateForChecking("a");if !ok{t.Fatal("lease failed")}
	p.CommitCandidateOutcomeWithMetrics(lease,true,80,80,400,40*time.Millisecond,8,0.1,10,true)
	client:=&Client{pool:p}
	stats:=client.ResolverRuntimeStats()
	if stats.Total!=2||stats.Active!=1||stats.Untested!=1||stats.FirstPassComplete{t.Fatalf("unexpected coverage snapshot: %+v",stats)}
	if stats.MeanThroughputKBps!=8||stats.MeanLossRatio!=0.1||stats.MeanCompositeScore<=0{t.Fatalf("canonical evaluation missing from stats: %+v",stats)}
	if fields:=strings.Split(client.RuntimeStatsCSV(),",");len(fields)!=11{t.Fatalf("CSV has %d fields, want 11: %q",len(fields),fields)}
}

func TestBackgroundQueryLimiterHonorsCancellation(t *testing.T) {
	limiter:=NewBackgroundQueryLimiter(time.Second)
	if err:=limiter.Acquire(context.Background());err!=nil{t.Fatal(err)}
	ctx,cancel:=context.WithCancel(context.Background());cancel()
	if err:=limiter.Acquire(ctx);err==nil{t.Fatal("cancelled limiter wait unexpectedly succeeded")}
}