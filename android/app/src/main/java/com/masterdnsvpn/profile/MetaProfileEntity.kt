package com.masterdnsvpn.profile

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.PrimaryKey
import java.util.UUID

@Entity(tableName = "meta_profiles")
data class MetaProfileEntity(
    @PrimaryKey
    val id: String = UUID.randomUUID().toString(),
    val name: String = "New Meta Profile",
    /** Comma-separated profile UUIDs. */
    val profileIds: String = "",
    /** 0..4 mapped to Go balancer strategies. */
    val balancingStrategy: Int = 0,
    /** "SOCKS5" or "TUN" — how the meta profile runs its sub-profiles. */
    @ColumnInfo(defaultValue = "'SOCKS5'")
    val tunnelMode: String = "SOCKS5",
    /** Port the SOCKS5 balancer/proxy listens on. 0 = auto-assign. */
    @ColumnInfo(defaultValue = "0")
    val socksPort: Int = 0,
    /** IP address the SOCKS5 listener binds to. Defaults to loopback. */
    @ColumnInfo(defaultValue = "'127.0.0.1'")
    val socksBindAddress: String = "127.0.0.1",
    val enabled: Boolean = true,
    val createdAt: Long = System.currentTimeMillis(),
    val updatedAt: Long = System.currentTimeMillis(),
)