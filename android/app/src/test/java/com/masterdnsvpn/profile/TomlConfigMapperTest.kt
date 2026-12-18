package com.masterdnsvpn.profile

import org.junit.Assert.assertEquals
import org.junit.Test

class TomlConfigMapperTest {
    @Test
    fun resolverPoolSettingsRoundTripThroughToml() {
        val source = ProfileEntity(
            name = "Round trip",
            domains = "t.example",
            encryptionKey = "test-key",
            autoSaveRankedResolvers = false,
            microBurstTestEnabled = true,
            microBurstPacketCount = 9,
            microBurstParallelism = 5,
            maxActiveResolvers = 7,
            minBurstThroughputKBps = 2.5,
            maxBurstLossRatio = 0.15,
            recheckBurstTestEnabled = false,
            recheckBurstPacketCount = 3,
            interactiveStatsEnabled = true,
            runtimeStatsIntervalSeconds = 12.0,
            recheckInactiveIntervalSeconds = 42.0,
            recheckServerIntervalSeconds = 1.5,
            recheckBatchSize = 6,
        )

        val exported = TomlConfigMapper.toToml(source)
        val imported = TomlConfigMapper.fromToml(exported, "Imported")

        assertEquals(source.autoSaveRankedResolvers, imported.autoSaveRankedResolvers)
        assertEquals(source.microBurstTestEnabled, imported.microBurstTestEnabled)
        assertEquals(source.microBurstPacketCount, imported.microBurstPacketCount)
        assertEquals(source.microBurstParallelism, imported.microBurstParallelism)
        assertEquals(source.maxActiveResolvers, imported.maxActiveResolvers)
        assertEquals(source.minBurstThroughputKBps, imported.minBurstThroughputKBps, 0.0)
        assertEquals(source.maxBurstLossRatio, imported.maxBurstLossRatio, 0.0)
        assertEquals(source.recheckBurstTestEnabled, imported.recheckBurstTestEnabled)
        assertEquals(source.recheckBurstPacketCount, imported.recheckBurstPacketCount)
        assertEquals(source.interactiveStatsEnabled, imported.interactiveStatsEnabled)
        assertEquals(source.runtimeStatsIntervalSeconds, imported.runtimeStatsIntervalSeconds, 0.0)
        assertEquals(source.recheckInactiveIntervalSeconds, imported.recheckInactiveIntervalSeconds, 0.0)
        assertEquals(source.recheckServerIntervalSeconds, imported.recheckServerIntervalSeconds, 0.0)
        assertEquals(source.recheckBatchSize, imported.recheckBatchSize)
    }
}