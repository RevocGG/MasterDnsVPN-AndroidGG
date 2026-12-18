package com.masterdnsvpn.profile

import org.junit.Assert.assertEquals
import org.junit.Test
import androidx.sqlite.db.SupportSQLiteDatabase
import java.lang.reflect.Proxy

class RoomMigrationMetadataTest {
    @Test
    fun migration1617ExecutesNonDestructiveColumnAddsWithExpectedDefaults() {
        val statements = mutableListOf<String>()
        val database = Proxy.newProxyInstance(
            SupportSQLiteDatabase::class.java.classLoader,
            arrayOf(SupportSQLiteDatabase::class.java),
        ) { _, method, args ->
            if (method.name == "execSQL") {
                statements += args!![0] as String
                null
            } else {
                error("Unexpected database call: ${method.name}")
            }
        } as SupportSQLiteDatabase

        MIGRATION_16_17.migrate(database)

        assertEquals(
            listOf(
                "ALTER TABLE profiles ADD COLUMN autoSaveRankedResolvers INTEGER NOT NULL DEFAULT 1",
                "ALTER TABLE profiles ADD COLUMN fdControlUnixSocket TEXT NOT NULL DEFAULT ''",
                "ALTER TABLE profiles ADD COLUMN microBurstTestEnabled INTEGER NOT NULL DEFAULT 1",
                "ALTER TABLE profiles ADD COLUMN microBurstPacketCount INTEGER NOT NULL DEFAULT 6",
                "ALTER TABLE profiles ADD COLUMN microBurstParallelism INTEGER NOT NULL DEFAULT 8",
                "ALTER TABLE profiles ADD COLUMN maxActiveResolvers INTEGER NOT NULL DEFAULT 15",
                "ALTER TABLE profiles ADD COLUMN minBurstThroughputKBps REAL NOT NULL DEFAULT 0.0",
                "ALTER TABLE profiles ADD COLUMN maxBurstLossRatio REAL NOT NULL DEFAULT 0.20",
                "ALTER TABLE profiles ADD COLUMN recheckBurstTestEnabled INTEGER NOT NULL DEFAULT 1",
                "ALTER TABLE profiles ADD COLUMN recheckBurstPacketCount INTEGER NOT NULL DEFAULT 4",
                "ALTER TABLE profiles ADD COLUMN interactiveStatsEnabled INTEGER NOT NULL DEFAULT 0",
                "ALTER TABLE profiles ADD COLUMN runtimeStatsIntervalSeconds REAL NOT NULL DEFAULT 60.0",
            ),
            statements,
        )
    }
}
