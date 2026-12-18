package com.masterdnsvpn.ui.screens

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.Alignment
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.FileOpen
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.IosShare
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material.icons.filled.Lock
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.filled.Visibility
import androidx.compose.material.icons.filled.VisibilityOff
import androidx.compose.material3.*
import androidx.compose.runtime.*
import kotlinx.coroutines.launch
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import com.masterdnsvpn.R
import com.masterdnsvpn.profile.ProfileEntity
import com.masterdnsvpn.ui.viewmodel.ProfileEditViewModel

/**
 * Full profile configuration screen.
 *
 * All 13 config sections are present.  Advanced sections are collapsed behind
 * [ExpandableSection] to avoid overwhelming new users.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ProfileEditScreen(
    profileId: String,
    onNavigateUp: () -> Unit,
    vm: ProfileEditViewModel = hiltViewModel(),
) {
    val profile by vm.profile.collectAsState()
    val saved by vm.saved.collectAsState()
    val resolverNavId by vm.resolverNavId.collectAsState()
    val importError by vm.importError.collectAsState()
    val validationError by vm.validationError.collectAsState()
    var saveBusy by remember { mutableStateOf(false) }
    val focusManager = LocalFocusManager.current
    val context = LocalContext.current
    val snackbarHostState = remember { SnackbarHostState() }
    val coroutineScope = rememberCoroutineScope()

    // Export options dialog state
    var showExportDialog by remember { mutableStateOf(false) }
    var exportHideIdentity by remember { mutableStateOf(false) }

    // Import: pick a text file → read contents → hand to VM
    val importLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.GetContent()
    ) { uri ->
        uri ?: return@rememberLauncherForActivityResult
        try {
            val text = context.contentResolver.openInputStream(uri)
                ?.bufferedReader()?.readText() ?: ""
            vm.importFromToml(text)
        } catch (e: Exception) {
            // surface as a snackbar — importError handles semantic errors
        }
    }

    // Export: open SAF file-save dialog → write toml content
    // Use application/octet-stream so the OS preserves the .toml extension we pass
    val exportLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.CreateDocument("application/octet-stream")
    ) { uri ->
        uri ?: return@rememberLauncherForActivityResult
        try {
            val toml = vm.exportToToml(exportHideIdentity)
            context.contentResolver.openOutputStream(uri)
                ?.bufferedWriter()?.use { it.write(toml) }
        } catch (_: Exception) { }
    }

    // MTU folder fallback warning (shown inline when the selected directory is not engine-writable)
    var mtuDirWarning by remember { mutableStateOf<String?>(null) }

    // MTU output directory picker
    val mtuDirLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocumentTree()
    ) { uri ->
        if (uri != null) {
            // Persist access so the path remains usable across reboots
            context.contentResolver.takePersistableUriPermission(
                uri,
                android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION or
                        android.content.Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
            )
            // Resolve to a real filesystem path for the Go runtime.
            // On Android 10+, direct write to shared storage is blocked (scoped storage);
            // resolveUriToPath returns the fallback app-scoped folder in that case.
            val (resolved, isFallback) = resolveUriToPath(context, uri)
            vm.update { copy(mtuServersFileDir = resolved) }
            if (isFallback) {
                mtuDirWarning = "Selected folder is not directly writable by the engine on this Android version (scoped storage). Saving to: $resolved"
            } else {
                mtuDirWarning = null
            }
        }
    }

    // Show import error as snackbar
    LaunchedEffect(importError) {
        importError?.let {
            snackbarHostState.showSnackbar(it)
            vm.clearImportError()
        }
    }

    // Show validation error as snackbar
    LaunchedEffect(validationError) {
        validationError?.let {
            saveBusy = false
            snackbarHostState.showSnackbar(it)
            vm.clearValidationError()
        }
    }

    LaunchedEffect(saved) {
        if (saved) {
            vm.clearSaved()   // reset flag before navigating — prevents double-trigger
            onNavigateUp()
        }
    }

    // ── Export options dialog ───────────────────────────────────────────────
    if (showExportDialog) {
        AlertDialog(
            onDismissRequest = { showExportDialog = false },
            title = { Text(stringResource(R.string.profile_export)) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("Choose export options:")
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(
                            checked = exportHideIdentity,
                            onCheckedChange = { exportHideIdentity = it },
                        )
                        Spacer(Modifier.width(4.dp))
                        Text("Hide domains & encryption key (Locked)")
                    }
                    Text(
                        "When enabled, anyone who imports this config won't be able to see domain names or the encryption key in the app.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            },
            confirmButton = {
                TextButton(onClick = {
                    showExportDialog = false
                    val safeName = profile.name
                        .replace(Regex("[^a-zA-Z0-9_-]"), "_")
                        .ifBlank { "profile" }
                    exportLauncher.launch("$safeName.toml")
                }) { Text("Export") }
            },
            dismissButton = {
                TextButton(onClick = { showExportDialog = false }) { Text(stringResource(R.string.btn_cancel)) }
            },
        )
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        topBar = {
            TopAppBar(
                title = { Text(if (profileId == "new") "New Profile" else "Edit Profile") },
                navigationIcon = {
                    IconButton(onClick = onNavigateUp) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back")
                    }
                },
                actions = {
                    // Import .toml
                    IconButton(onClick = { importLauncher.launch("*/*") }) {
                        Icon(Icons.Default.FileOpen, contentDescription = "Import .toml")
                    }
                    // Export .toml (opens options dialog) — blocked for locked profiles
                    IconButton(
                        onClick = {
                            if (profile.identityLocked) {
                                coroutineScope.launch {
                                    snackbarHostState.showSnackbar("Cannot export a locked profile — identity fields are protected.")
                                }
                            } else {
                                showExportDialog = true
                            }
                        },
                    ) {
                        Icon(Icons.Default.IosShare, contentDescription = "Export .toml")
                    }
                    // Save
                    IconButton(
                        onClick = {
                            if (!saveBusy) {
                                saveBusy = true
                                focusManager.clearFocus(force = true)
                                vm.save()
                            }
                        },
                        enabled = !saveBusy,
                    ) {
                        if (saveBusy) {
                            CircularProgressIndicator(
                                modifier = androidx.compose.ui.Modifier.size(20.dp),
                                strokeWidth = 2.dp,
                            )
                        } else {
                            Icon(Icons.Default.Check, "Save")
                        }
                    }
                },
            )
        }
    ) { padding ->
        Column(
            modifier = Modifier
                .padding(padding)
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            // Meta
            ProfileTextField("Profile Name", profile.name) { vm.update { copy(name = it) } }

            // Tunnel mode selector
            TunnelModeSelector(profile.tunnelMode) { vm.update { copy(tunnelMode = it) } }

            // NOTE: per-profile resolver editing was removed — all profiles now
            // use the resolver lists managed on the Home-screen Resolvers card.

            // ── Section 1: Tunnel Identity & Security ─────────────────────────
            ExpandableSection("1. Tunnel Identity & Security", expanded = true) {
                if (profile.identityLocked) {
                    LockedField("DOMAINS")
                } else {
                    DomainsTextField(profile.domains) { vm.update { copy(domains = it) } }
                }
                EncryptionMethodSelector(profile.dataEncryptionMethod) {
                    vm.update { copy(dataEncryptionMethod = it) }
                }
                if (profile.identityLocked) {
                    LockedField("ENCRYPTION_KEY")
                } else {
                    PasswordField("ENCRYPTION_KEY", profile.encryptionKey) {
                        vm.update { copy(encryptionKey = it) }
                    }
                }
            }

            // ── Section 2: Local Proxy Listener ────────────────────────────────
            ExpandableSection("2. Local Proxy Listener") {
                ProtocolTypeSelector(profile.protocolType) { vm.update { copy(protocolType = it) } }
                ProfileTextField("LISTEN_IP", profile.listenIP, hint = "LISTEN_IP") {
                    vm.update { copy(listenIP = it) }
                }
                ProfileIntField("LISTEN_PORT", profile.listenPort, hint = "LISTEN_PORT") {
                    vm.update { copy(listenPort = it) }
                }
                SwitchRow("SOCKS5_AUTH", profile.socks5Auth) { vm.update { copy(socks5Auth = it) } }
                if (profile.socks5Auth) {
                    ProfileTextField("SOCKS5_USER", profile.socks5User, hint = "SOCKS5_USER") {
                        vm.update { copy(socks5User = it) }
                    }
                    PasswordField("SOCKS5_PASS", profile.socks5Pass, hint = "SOCKS5_PASS") {
                        vm.update { copy(socks5Pass = it) }
                    }
                }
            }

            // ── Section 3: Local DNS Service ───────────────────────────────────
            ExpandableSection("3. Local DNS Service") {
                SwitchRow("LOCAL_DNS_ENABLED", profile.localDnsEnabled) { vm.update { copy(localDnsEnabled = it) } }
                if (profile.localDnsEnabled) {
                    ProfileTextField("LOCAL_DNS_IP", profile.localDnsIP, hint = "LOCAL_DNS_IP") {
                        vm.update { copy(localDnsIP = it) }
                    }
                    ProfileIntField("LOCAL_DNS_PORT", profile.localDnsPort, hint = "LOCAL_DNS_PORT") {
                        vm.update { copy(localDnsPort = it) }
                    }
                    ProfileIntField("LOCAL_DNS_CACHE_MAX_RECORDS", profile.localDnsCacheMaxRecords) {
                        vm.update { copy(localDnsCacheMaxRecords = it) }
                    }
                    ProfileDoubleField("LOCAL_DNS_CACHE_TTL_SECONDS", profile.localDnsCacheTtlSeconds) {
                        vm.update { copy(localDnsCacheTtlSeconds = it) }
                    }
                    ProfileDoubleField("LOCAL_DNS_PENDING_TIMEOUT_SECONDS", profile.localDnsPendingTimeoutSec) {
                        vm.update { copy(localDnsPendingTimeoutSec = it) }
                    }
                    ProfileDoubleField("DNS_RESPONSE_FRAGMENT_TIMEOUT_SECONDS", profile.dnsResponseFragmentTimeoutSeconds) {
                        vm.update { copy(dnsResponseFragmentTimeoutSeconds = it) }
                    }
                    SwitchRow("LOCAL_DNS_CACHE_PERSIST_TO_FILE", profile.localDnsCachePersist) {
                        vm.update { copy(localDnsCachePersist = it) }
                    }
                    ProfileDoubleField("LOCAL_DNS_CACHE_FLUSH_INTERVAL_SECONDS", profile.localDnsCacheFlushSec) {
                        vm.update { copy(localDnsCacheFlushSec = it) }
                    }
                }
            }

            // ── Section 4: Resolver Selection, Duplication & Health ────────────
            ExpandableSection("4. Resolver Selection, Duplication & Health") {
                BalancingStrategySelector(profile.resolverBalancingStrategy) {
                    vm.update { copy(resolverBalancingStrategy = it) }
                }
                ProfileIntField("PACKET_DUPLICATION_COUNT", profile.packetDuplicationCount) {
                    vm.update { copy(packetDuplicationCount = it) }
                }
                ProfileIntField("SETUP_PACKET_DUPLICATION_COUNT", profile.setupPacketDuplicationCount) {
                    vm.update { copy(setupPacketDuplicationCount = it) }
                }
                ProfileIntField("STREAM_RESOLVER_FAILOVER_RESEND_THRESHOLD", profile.streamResolverFailoverResendThreshold) {
                    vm.update { copy(streamResolverFailoverResendThreshold = it) }
                }
                ProfileDoubleField("STREAM_RESOLVER_FAILOVER_COOLDOWN", profile.streamResolverFailoverCooldownSec) {
                    vm.update { copy(streamResolverFailoverCooldownSec = it) }
                }
                SwitchRow("AUTO_SAVE_RANKED_RESOLVERS", profile.autoSaveRankedResolvers) {
                    vm.update { copy(autoSaveRankedResolvers = it) }
                }
                SwitchRow("RECHECK_INACTIVE_SERVERS_ENABLED", profile.recheckInactiveServersEnabled) {
                    vm.update { copy(recheckInactiveServersEnabled = it) }
                }
                SwitchRow("AUTO_DISABLE_TIMEOUT_SERVERS", profile.autoDisableTimeoutServers) {
                    vm.update { copy(autoDisableTimeoutServers = it) }
                }
                ProfileDoubleField("AUTO_DISABLE_TIMEOUT_WINDOW_SECONDS", profile.autoDisableTimeoutWindowSeconds) {
                    vm.update { copy(autoDisableTimeoutWindowSeconds = it) }
                }
                SwitchRow("BASE_ENCODE_DATA", profile.baseEncodeData) {
                    vm.update { copy(baseEncodeData = it) }
                }
            }

            // ── Section 5: Compression ─────────────────────────────────────────
            ExpandableSection("5. Compression") {
                CompressionTypeSelector("UPLOAD_COMPRESSION_TYPE", profile.uploadCompressionType) {
                    vm.update { copy(uploadCompressionType = it) }
                }
                CompressionTypeSelector("DOWNLOAD_COMPRESSION_TYPE", profile.downloadCompressionType) {
                    vm.update { copy(downloadCompressionType = it) }
                }
                ProfileIntField("COMPRESSION_MIN_SIZE", profile.compressionMinSize) {
                    vm.update { copy(compressionMinSize = it) }
                }
            }

            // ── Section 6: MTU Discovery ───────────────────────────────────────
            ExpandableSection("6. MTU Discovery") {
                ProfileIntField("MIN_UPLOAD_MTU", profile.minUploadMTU) { vm.update { copy(minUploadMTU = it) } }
                ProfileIntField("MIN_DOWNLOAD_MTU", profile.minDownloadMTU) { vm.update { copy(minDownloadMTU = it) } }
                ProfileIntField("MAX_UPLOAD_MTU", profile.maxUploadMTU) { vm.update { copy(maxUploadMTU = it) } }
                ProfileIntField("MAX_DOWNLOAD_MTU", profile.maxDownloadMTU) { vm.update { copy(maxDownloadMTU = it) } }
                SwitchRow("AUTO_REMOVE_LOW_MTU_SERVERS", profile.autoRemoveLowMtuServers) {
                    vm.update { copy(autoRemoveLowMtuServers = it) }
                }
                ProfileIntField("MTU_TEST_RETRIES", profile.mtuTestRetries) { vm.update { copy(mtuTestRetries = it) } }
                ProfileDoubleField("MTU_TEST_TIMEOUT", profile.mtuTestTimeout) { vm.update { copy(mtuTestTimeout = it) } }
                ProfileIntField("MTU_TEST_PARALLELISM", profile.mtuTestParallelism) { vm.update { copy(mtuTestParallelism = it) } }
                SwitchRow("MICRO_BURST_TEST_ENABLED", profile.microBurstTestEnabled) {
                    vm.update { copy(microBurstTestEnabled = it) }
                }
                ProfileIntField("MICRO_BURST_PACKET_COUNT", profile.microBurstPacketCount) {
                    vm.update { copy(microBurstPacketCount = it) }
                }
                ProfileIntField("MICRO_BURST_PARALLELISM", profile.microBurstParallelism) {
                    vm.update { copy(microBurstParallelism = it) }
                }
                ProfileIntField("MAX_ACTIVE_RESOLVERS", profile.maxActiveResolvers) {
                    vm.update { copy(maxActiveResolvers = it) }
                }
                ProfileDoubleField("MIN_BURST_THROUGHPUT_KBPS", profile.minBurstThroughputKBps) {
                    vm.update { copy(minBurstThroughputKBps = it) }
                }
                ProfileDoubleField("MAX_BURST_LOSS_RATIO", profile.maxBurstLossRatio) {
                    vm.update { copy(maxBurstLossRatio = it) }
                }
                SwitchRow("RECHECK_BURST_TEST_ENABLED", profile.recheckBurstTestEnabled) {
                    vm.update { copy(recheckBurstTestEnabled = it) }
                }
                ProfileIntField("RECHECK_BURST_PACKET_COUNT", profile.recheckBurstPacketCount) {
                    vm.update { copy(recheckBurstPacketCount = it) }
                }
                SwitchRow("SAVE_MTU_SERVERS_TO_FILE", profile.saveMtuServersToFile) {
                    vm.update { copy(saveMtuServersToFile = it) }
                }
                if (profile.saveMtuServersToFile) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        OutlinedTextField(
                            value = profile.mtuServersFileDir.ifBlank { "(internal app folder)" },
                            onValueChange = {},
                            readOnly = true,
                            label = { Text("OUTPUT_DIRECTORY") },
                            modifier = Modifier.weight(1f),
                            colors = OutlinedTextFieldDefaults.colors(
                                focusedBorderColor = com.masterdnsvpn.ui.theme.CyanAccent,
                                unfocusedBorderColor = com.masterdnsvpn.ui.theme.TextSecondary.copy(alpha = 0.4f),
                                focusedLabelColor = com.masterdnsvpn.ui.theme.CyanAccent,
                                unfocusedLabelColor = com.masterdnsvpn.ui.theme.TextSecondary,
                                focusedTextColor = com.masterdnsvpn.ui.theme.TextPrimary,
                                unfocusedTextColor = com.masterdnsvpn.ui.theme.TextPrimary,
                                cursorColor = com.masterdnsvpn.ui.theme.CyanAccent,
                            ),
                        )
                        Spacer(Modifier.width(8.dp))
                        IconButton(onClick = { mtuDirLauncher.launch(null) }) {
                            Icon(
                                Icons.Default.Folder,
                                contentDescription = "Choose directory",
                                tint = com.masterdnsvpn.ui.theme.CyanAccent,
                            )
                        }
                    }
                    mtuDirWarning?.let { warning ->
                        Spacer(Modifier.height(6.dp))
                        MtuDirWarningCard(message = warning, onDismiss = { mtuDirWarning = null })
                        Spacer(Modifier.height(4.dp))
                    }
                    ProfileTextField("MTU_SERVERS_FILE_NAME", profile.mtuServersFileName) {
                        vm.update { copy(mtuServersFileName = it) }
                    }
                    ProfileTextField("MTU_SERVERS_FILE_FORMAT", profile.mtuServersFileFormat) {
                        vm.update { copy(mtuServersFileFormat = it) }
                    }
                    ProfileTextField("MTU_USING_SECTION_SEPARATOR_TEXT", profile.mtuUsingSeparatorText) {
                        vm.update { copy(mtuUsingSeparatorText = it) }
                    }
                    ProfileTextField("MTU_REMOVED_SERVER_LOG_FORMAT", profile.mtuRemovedServerLogFormat) {
                        vm.update { copy(mtuRemovedServerLogFormat = it) }
                    }
                    ProfileTextField("MTU_ADDED_SERVER_LOG_FORMAT", profile.mtuAddedServerLogFormat) {
                        vm.update { copy(mtuAddedServerLogFormat = it) }
                    }
                    ProfileTextField("MTU_REACTIVE_ADDED_SERVER_LOG_FORMAT", profile.mtuReactiveAddedServerLogFormat) {
                        vm.update { copy(mtuReactiveAddedServerLogFormat = it) }
                    }
                }
            }

            // ── Section 7: Runtime Workers, Queues & Timers ────────────────────
            ExpandableSection("7. Runtime Workers, Queues & Timers") {
                ProfileIntField("RX_TX_WORKERS", profile.rxTxWorkers) { vm.update { copy(rxTxWorkers = it) } }
                ProfileIntField("TUNNEL_PROCESS_WORKERS", profile.tunnelProcessWorkers) { vm.update { copy(tunnelProcessWorkers = it) } }
                ProfileDoubleField("TUNNEL_PACKET_TIMEOUT_SECONDS", profile.tunnelPacketTimeoutSec) { vm.update { copy(tunnelPacketTimeoutSec = it) } }
                ProfileDoubleField("DISPATCHER_IDLE_POLL_INTERVAL_SECONDS", profile.dispatcherIdlePollIntervalSeconds) { vm.update { copy(dispatcherIdlePollIntervalSeconds = it) } }
                ProfileIntField("RX_CHANNEL_SIZE", profile.rxChannelSize) { vm.update { copy(rxChannelSize = it) } }
                ProfileDoubleField("SOCKS_UDP_ASSOCIATE_READ_TIMEOUT_SECONDS", profile.socksUdpAssociateReadTimeoutSeconds) {
                    vm.update { copy(socksUdpAssociateReadTimeoutSeconds = it) }
                }
                ProfileDoubleField("CLIENT_TERMINAL_STREAM_RETENTION_SECONDS", profile.clientTerminalStreamRetentionSeconds) {
                    vm.update { copy(clientTerminalStreamRetentionSeconds = it) }
                }
                ProfileDoubleField("CLIENT_CANCELLED_SETUP_RETENTION_SECONDS", profile.clientCancelledSetupRetentionSeconds) {
                    vm.update { copy(clientCancelledSetupRetentionSeconds = it) }
                }
                ProfileDoubleField("SESSION_INIT_RETRY_BASE_SECONDS", profile.sessionInitRetryBaseSeconds) {
                    vm.update { copy(sessionInitRetryBaseSeconds = it) }
                }
                ProfileDoubleField("SESSION_INIT_RETRY_STEP_SECONDS", profile.sessionInitRetryStepSeconds) {
                    vm.update { copy(sessionInitRetryStepSeconds = it) }
                }
                ProfileIntField("SESSION_INIT_RETRY_LINEAR_AFTER", profile.sessionInitRetryLinearAfter) {
                    vm.update { copy(sessionInitRetryLinearAfter = it) }
                }
                ProfileDoubleField("SESSION_INIT_RETRY_MAX_SECONDS", profile.sessionInitRetryMaxSeconds) {
                    vm.update { copy(sessionInitRetryMaxSeconds = it) }
                }
                ProfileDoubleField("SESSION_INIT_BUSY_RETRY_INTERVAL_SECONDS", profile.sessionInitBusyRetryIntervalSeconds) {
                    vm.update { copy(sessionInitBusyRetryIntervalSeconds = it) }
                }
                ProfileIntField("SESSION_INIT_RACING_COUNT", profile.sessionInitRacingCount) {
                    vm.update { copy(sessionInitRacingCount = it) }
                }
                ProfileDoubleField("PING_AGGRESSIVE_INTERVAL_SECONDS", profile.pingAggressiveIntervalSeconds) { vm.update { copy(pingAggressiveIntervalSeconds = it) } }
                ProfileDoubleField("PING_LAZY_INTERVAL_SECONDS", profile.pingLazyIntervalSeconds) { vm.update { copy(pingLazyIntervalSeconds = it) } }
                ProfileDoubleField("PING_COOLDOWN_INTERVAL_SECONDS", profile.pingCooldownIntervalSeconds) { vm.update { copy(pingCooldownIntervalSeconds = it) } }
                ProfileDoubleField("PING_COLD_INTERVAL_SECONDS", profile.pingColdIntervalSeconds) { vm.update { copy(pingColdIntervalSeconds = it) } }
                ProfileDoubleField("PING_WARM_THRESHOLD_SECONDS", profile.pingWarmThresholdSeconds) { vm.update { copy(pingWarmThresholdSeconds = it) } }
                ProfileDoubleField("PING_COOL_THRESHOLD_SECONDS", profile.pingCoolThresholdSeconds) { vm.update { copy(pingCoolThresholdSeconds = it) } }
                ProfileDoubleField("PING_COLD_THRESHOLD_SECONDS", profile.pingColdThresholdSeconds) { vm.update { copy(pingColdThresholdSeconds = it) } }
                ProfileDoubleField("RUNTIME_STATS_INTERVAL_SECONDS", profile.runtimeStatsIntervalSeconds) {
                    vm.update { copy(runtimeStatsIntervalSeconds = it) }
                }
            }

            // ── Section 8: ARQ Reliability & Packing ──────────────────────────
            ExpandableSection("8. ARQ Reliability & Packing") {
                ProfileIntField("MAX_PACKETS_PER_BATCH", profile.maxPacketsPerBatch) { vm.update { copy(maxPacketsPerBatch = it) } }
                ProfileIntField("ARQ_WINDOW_SIZE", profile.arqWindowSize) { vm.update { copy(arqWindowSize = it) } }
                ProfileDoubleField("ARQ_INITIAL_RTO_SECONDS", profile.arqInitialRtoSeconds) { vm.update { copy(arqInitialRtoSeconds = it) } }
                ProfileDoubleField("ARQ_MAX_RTO_SECONDS", profile.arqMaxRtoSeconds) { vm.update { copy(arqMaxRtoSeconds = it) } }
                ProfileDoubleField("ARQ_CONTROL_INITIAL_RTO_SECONDS", profile.arqControlInitialRtoSeconds) { vm.update { copy(arqControlInitialRtoSeconds = it) } }
                ProfileDoubleField("ARQ_CONTROL_MAX_RTO_SECONDS", profile.arqControlMaxRtoSeconds) { vm.update { copy(arqControlMaxRtoSeconds = it) } }
                ProfileIntField("ARQ_MAX_CONTROL_RETRIES", profile.arqMaxControlRetries) { vm.update { copy(arqMaxControlRetries = it) } }
                ProfileDoubleField("ARQ_INACTIVITY_TIMEOUT_SECONDS", profile.arqInactivityTimeoutSeconds) { vm.update { copy(arqInactivityTimeoutSeconds = it) } }
                ProfileDoubleField("ARQ_DATA_PACKET_TTL_SECONDS", profile.arqDataPacketTtlSeconds) { vm.update { copy(arqDataPacketTtlSeconds = it) } }
                ProfileDoubleField("ARQ_CONTROL_PACKET_TTL_SECONDS", profile.arqControlPacketTtlSeconds) { vm.update { copy(arqControlPacketTtlSeconds = it) } }
                ProfileIntField("ARQ_MAX_DATA_RETRIES", profile.arqMaxDataRetries) { vm.update { copy(arqMaxDataRetries = it) } }
                ProfileIntField("ARQ_DATA_NACK_MAX_GAP", profile.arqDataNackMaxGap) { vm.update { copy(arqDataNackMaxGap = it) } }
                ProfileDoubleField("ARQ_DATA_NACK_INITIAL_DELAY_SECONDS", profile.arqDataNackInitialDelaySeconds) { vm.update { copy(arqDataNackInitialDelaySeconds = it) } }
                ProfileDoubleField("ARQ_DATA_NACK_REPEAT_SECONDS", profile.arqDataNackRepeatSeconds) { vm.update { copy(arqDataNackRepeatSeconds = it) } }
                ProfileDoubleField("ARQ_TERMINAL_DRAIN_TIMEOUT_SECONDS", profile.arqTerminalDrainTimeoutSec) { vm.update { copy(arqTerminalDrainTimeoutSec = it) } }
                ProfileDoubleField("ARQ_TERMINAL_ACK_WAIT_TIMEOUT_SECONDS", profile.arqTerminalAckWaitTimeoutSec) { vm.update { copy(arqTerminalAckWaitTimeoutSec = it) } }
            }

            // ── Section 9: Logging ─────────────────────────────────────────────
            ExpandableSection("9. Logging") {
                LogLevelSelector(profile.logLevel) { vm.update { copy(logLevel = it) } }
            }

            // ── Advanced (extra fields not in the simple config sample) ────────
            ExpandableSection("Advanced") {
                ProfileIntField("TX_CHANNEL_SIZE", profile.txChannelSize) { vm.update { copy(txChannelSize = it) } }
                ProfileIntField("RESOLVER_UDP_CONNECTION_POOL_SIZE", profile.resolverUdpConnectionPoolSize) {
                    vm.update { copy(resolverUdpConnectionPoolSize = it) }
                }
                ProfileIntField("STREAM_QUEUE_INITIAL_CAPACITY", profile.streamQueueInitialCapacity) {
                    vm.update { copy(streamQueueInitialCapacity = it) }
                }
                ProfileIntField("ORPHAN_QUEUE_INITIAL_CAPACITY", profile.orphanQueueInitialCapacity) {
                    vm.update { copy(orphanQueueInitialCapacity = it) }
                }
                ProfileIntField("DNS_RESPONSE_FRAGMENT_STORE_CAPACITY", profile.dnsResponseFragmentStoreCap) {
                    vm.update { copy(dnsResponseFragmentStoreCap = it) }
                }
                ProfileDoubleField("RECHECK_INACTIVE_INTERVAL_SECONDS", profile.recheckInactiveIntervalSeconds) {
                    vm.update { copy(recheckInactiveIntervalSeconds = it) }
                }
                ProfileDoubleField("RECHECK_SERVER_INTERVAL_SECONDS", profile.recheckServerIntervalSeconds) {
                    vm.update { copy(recheckServerIntervalSeconds = it) }
                }
                ProfileIntField("RECHECK_BATCH_SIZE", profile.recheckBatchSize) {
                    vm.update { copy(recheckBatchSize = it) }
                }
                ProfileIntField("AUTO_DISABLE_MIN_OBSERVATIONS", profile.autoDisableMinObservations) {
                    vm.update { copy(autoDisableMinObservations = it) }
                }
                ProfileDoubleField("AUTO_DISABLE_CHECK_INTERVAL_SECONDS", profile.autoDisableCheckIntervalSeconds) {
                    vm.update { copy(autoDisableCheckIntervalSeconds = it) }
                }
            }
        }
    }
}

// ---------------------------------------------------------------------------
// Reusable field composables
// ---------------------------------------------------------------------------

@Composable
private fun MtuDirWarningCard(message: String, onDismiss: () -> Unit) {
    val orange = Color(0xFFFF9800)
    val orangeGlassBg = Color(0xFF2B1800)
    val orangeGlassBorder = orange.copy(alpha = 0.55f)
    val shape = RoundedCornerShape(16.dp)

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(shape)
            .background(
                brush = androidx.compose.ui.graphics.Brush.verticalGradient(
                    colors = listOf(
                        orangeGlassBg.copy(alpha = 0.93f),
                        Color(0xFF1A0D00).copy(alpha = 0.97f),
                    )
                )
            )
            .border(
                border = androidx.compose.foundation.BorderStroke(1.dp, orangeGlassBorder),
                shape = shape,
            )
            .padding(horizontal = 16.dp, vertical = 14.dp),
    ) {
        Row(verticalAlignment = Alignment.Top) {
            Icon(
                Icons.Default.Warning,
                contentDescription = null,
                tint = orange,
                modifier = Modifier.size(20.dp).padding(top = 1.dp),
            )
            Spacer(Modifier.width(10.dp))
            Text(
                text = message,
                color = Color(0xFFFFE0B2),
                fontSize = 13.sp,
                lineHeight = 18.sp,
                modifier = Modifier.weight(1f),
            )
            Spacer(Modifier.width(8.dp))
            IconButton(
                onClick = onDismiss,
                modifier = Modifier.size(24.dp),
            ) {
                Icon(
                    Icons.Default.Close,
                    contentDescription = "Dismiss",
                    tint = orange.copy(alpha = 0.7f),
                    modifier = Modifier.size(16.dp),
                )
            }
        }
    }
}

/**
 * Attempt to resolve a SAF tree URI to a real filesystem path the Go engine can write to.
 * Returns Pair(path, isFallback).
 * isFallback = true means the selected folder was not directly writable (e.g. due to
 * Android 10+ scoped storage enforcement), and the app-scoped documents dir was used instead.
 */
private fun resolveUriToPath(context: android.content.Context, uri: android.net.Uri): Pair<String, Boolean> {
    try {
        // Most common case on Android 10+: primary external storage
        // content://com.android.externalstorage.documents/tree/primary:path/to/dir
        val docId = android.provider.DocumentsContract.getTreeDocumentId(uri)
        if (docId != null) {
            val split = docId.split(":")
            val type = split.getOrElse(0) { "" }
            val relativePath = split.getOrElse(1) { "" }
            if (type.equals("primary", ignoreCase = true)) {
                val root = android.os.Environment.getExternalStorageDirectory()
                val path = if (relativePath.isBlank()) root.absolutePath else "${root.absolutePath}/$relativePath"
                val dir = java.io.File(path)
                // On Android 10+ (API 29+), apps cannot write to shared external storage
                // via direct filesystem access — scoped storage blocks it even with SAF.
                // The Go engine uses os.WriteFile (not ContentResolver), so we probe-write
                // to verify actual filesystem access before trusting the path.
                if ((dir.exists() || dir.mkdirs()) && dir.canWrite()) {
                    // Double-check by attempting a probe write — canWrite() can lie on some OEMs
                    val probe = java.io.File(dir, ".masterdnsvpn_probe_${System.nanoTime()}")
                    try {
                        if (probe.createNewFile()) {
                            probe.delete()
                            return Pair(dir.absolutePath, false)
                        }
                    } catch (_: Exception) {
                        probe.delete()
                    }
                }
            }
        }
    } catch (_: Exception) {}
    // Fallback: app-scoped external documents directory — always writable, visible in
    // file manager at Android/data/com.masterdnsvpn/files/Documents/
    val fallback = context.getExternalFilesDir(android.os.Environment.DIRECTORY_DOCUMENTS)
        ?: context.filesDir
    fallback.mkdirs()
    return Pair(fallback.absolutePath, true)
}

@Composable
fun DomainsTextField(
    value: String,
    onValueChange: (String) -> Unit,
) {
    // Internal representation: one domain per line; stored value: comma-separated
    fun toDisplay(csv: String) = csv.split(",").map { it.trim() }.filter { it.isNotBlank() }.joinToString("\n")
    fun toCsv(display: String) = display.lines().map { it.trim() }.filter { it.isNotBlank() }.joinToString(",")

    var local by remember(value) { mutableStateOf(toDisplay(value)) }
    OutlinedTextField(
        value = local,
        onValueChange = { raw ->
            local = raw
            onValueChange(toCsv(raw))
        },
        label = { Text("DOMAINS") },
        placeholder = { Text("One domain per line", style = MaterialTheme.typography.labelSmall) },
        modifier = Modifier.fillMaxWidth(),
        minLines = 2,
        maxLines = 8,
        supportingText = {
            val count = local.lines().count { it.isNotBlank() }
            Text("$count domain(s)", style = MaterialTheme.typography.labelSmall)
        },
    )
}

@Composable
fun ProfileTextField(
    label: String,
    value: String,
    hint: String = label,
    onValueChange: (String) -> Unit,
) {
    var local by remember { mutableStateOf(value) }
    var focused by remember { mutableStateOf(false) }
    LaunchedEffect(value) { if (!focused) local = value }
    OutlinedTextField(
        value = local,
        onValueChange = { local = it; onValueChange(it) },
        label = { Text(label) },
        placeholder = { Text(hint, style = MaterialTheme.typography.labelSmall) },
        modifier = Modifier
            .fillMaxWidth()
            .onFocusChanged { state ->
                focused = state.isFocused
                if (!state.isFocused && local != value) onValueChange(local)
            },
        singleLine = true,
    )
}

@Composable
fun PasswordField(label: String, value: String, hint: String = label, onValueChange: (String) -> Unit) {
    var visible by remember { mutableStateOf(false) }
    var local by remember { mutableStateOf(value) }
    var focused by remember { mutableStateOf(false) }
    LaunchedEffect(value) { if (!focused) local = value }
    OutlinedTextField(
        value = local,
        onValueChange = { local = it; onValueChange(it) },
        label = { Text(label) },
        placeholder = { Text(hint, style = MaterialTheme.typography.labelSmall) },
        modifier = Modifier
            .fillMaxWidth()
            .onFocusChanged { state ->
                focused = state.isFocused
                if (!state.isFocused && local != value) onValueChange(local)
            },
        singleLine = true,
        visualTransformation = if (visible)
            androidx.compose.ui.text.input.VisualTransformation.None
        else
            androidx.compose.ui.text.input.PasswordVisualTransformation(),
        trailingIcon = {
            IconButton(onClick = { visible = !visible }) {
                Icon(
                    if (visible) Icons.Filled.Visibility else Icons.Filled.VisibilityOff,
                    contentDescription = "Toggle visibility",
                )
            }
        },
    )
}

@Composable
fun ProfileIntField(label: String, value: Int, hint: String = label, onValueChange: (Int) -> Unit) {
    var text by remember { mutableStateOf(value.toString()) }
    var focused by remember { mutableStateOf(false) }
    // Only sync external value changes when the field is not being edited
    LaunchedEffect(value) { if (!focused) text = value.toString() }
    OutlinedTextField(
        value = text,
        onValueChange = {
            text = it
            it.toIntOrNull()?.let { v -> onValueChange(v) }
        },
        label = { Text(label) },
        placeholder = { Text(hint, style = MaterialTheme.typography.labelSmall) },
        modifier = Modifier
            .fillMaxWidth()
            .onFocusChanged { state ->
                focused = state.isFocused
                if (!state.isFocused) {
                    // When losing focus (e.g. user presses Save), commit the
                    // current text or reset to the last valid ViewModel value.
                    val parsed = text.toIntOrNull()
                    if (parsed != null) onValueChange(parsed)
                    else text = value.toString()
                }
            },
        singleLine = true,
        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
            keyboardType = androidx.compose.ui.text.input.KeyboardType.Number,
        ),
    )
}

@Composable
fun ProfileDoubleField(label: String, value: Double, onValueChange: (Double) -> Unit) {
    var text by remember { mutableStateOf(value.toString()) }
    var focused by remember { mutableStateOf(false) }
    // Only sync external value changes when the field is not being edited
    LaunchedEffect(value) { if (!focused) text = value.toString() }
    OutlinedTextField(
        value = text,
        onValueChange = { s ->
            text = s
            s.toDoubleOrNull()?.let { onValueChange(it) }
        },
        label = { Text(label) },
        modifier = Modifier
            .fillMaxWidth()
            .onFocusChanged { state ->
                focused = state.isFocused
                if (!state.isFocused) {
                    val parsed = text.toDoubleOrNull()
                    if (parsed != null) onValueChange(parsed)
                    else text = value.toString()
                }
            },
        singleLine = true,
        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
            keyboardType = androidx.compose.ui.text.input.KeyboardType.Decimal,
        ),
    )
}

@Composable
fun SwitchRow(label: String, checked: Boolean, onCheckedChange: (Boolean) -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = androidx.compose.ui.Alignment.CenterVertically,
    ) {
        Text(label, style = MaterialTheme.typography.bodyMedium)
        Switch(checked = checked, onCheckedChange = onCheckedChange)
    }
}

@Composable
fun TunnelModeSelector(mode: String, onSelect: (String) -> Unit) {
    val options = listOf("SOCKS5", "TUN")
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        options.forEach { option ->
            FilterChip(
                selected = mode == option,
                onClick = { onSelect(option) },
                label = { Text(option) },
            )
        }
    }
}

@Composable
fun ProtocolTypeSelector(type: String, onSelect: (String) -> Unit) {
    val options = listOf("SOCKS5", "TCP")
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        options.forEach { option ->
            FilterChip(
                selected = type == option,
                onClick = { onSelect(option) },
                label = { Text(option) },
            )
        }
    }
}

@Composable
fun BalancingStrategySelector(strategy: Int, onSelect: (Int) -> Unit) {
    val options = listOf(
        0 to "RR Default",
        1 to "Random",
        2 to "Round-Robin",
        3 to "Least-Loss",
        4 to "Lowest-Latency",
        5 to "Hybrid Score",
        6 to "Loss Then Latency",
        7 to "Least Loss Top Random",
        8 to "Least Loss Top Round-Robin",
    )
    Column {
        Text("RESOLVER_BALANCING_STRATEGY", style = MaterialTheme.typography.labelMedium)
        options.forEach { (value, label) ->
            Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                RadioButton(selected = strategy == value, onClick = { onSelect(value) })
                Text(label, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
fun CompressionTypeSelector(label: String, type: Int, onSelect: (Int) -> Unit) {
    val options = listOf(0 to "None", 1 to "Zstd", 2 to "LZ4", 3 to "Zlib")
    Column {
        Text(label, style = MaterialTheme.typography.labelMedium)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            options.forEach { (value, name) ->
                FilterChip(
                    selected = type == value,
                    onClick = { onSelect(value) },
                    label = { Text(name) },
                )
            }
        }
    }
}

@Composable
fun EncryptionMethodSelector(method: Int, onSelect: (Int) -> Unit) {
    val options = listOf(
        0 to "None",
        1 to "XOR",
        2 to "ChaCha20",
        3 to "AES-128-GCM",
        4 to "AES-192-GCM",
        5 to "AES-256-GCM",
    )
    Column {
        Text("DATA_ENCRYPTION_METHOD", style = MaterialTheme.typography.labelMedium)
        options.forEach { (value, label) ->
            Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                RadioButton(selected = method == value, onClick = { onSelect(value) })
                Text(label, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
fun LogLevelSelector(level: String, onSelect: (String) -> Unit) {
    val options = listOf("DEBUG", "INFO", "WARN", "ERROR")
    Column {
        Text("LOG_LEVEL", style = MaterialTheme.typography.labelMedium)
        Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            options.forEach { option ->
                FilterChip(
                    selected = level == option,
                    onClick = { onSelect(option) },
                    label = { Text(option) },
                )
            }
        }
    }
}

@Composable
fun ExpandableSection(
    title: String,
    expanded: Boolean = false,
    content: @Composable ColumnScope.() -> Unit,
) {
    var isExpanded by remember { mutableStateOf(expanded) }
    ElevatedCard(modifier = Modifier.fillMaxWidth()) {
        Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = androidx.compose.ui.Alignment.CenterVertically,
            ) {
                Text(title, style = MaterialTheme.typography.titleSmall)
                IconButton(onClick = { isExpanded = !isExpanded }) {
                    Icon(
                        if (isExpanded) Icons.Default.KeyboardArrowUp else Icons.Default.KeyboardArrowDown,
                        contentDescription = if (isExpanded) "Collapse" else "Expand",
                    )
                }
            }
            if (isExpanded) {
                Spacer(Modifier.height(8.dp))
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    content()
                }
            }
        }
    }
}

/** Read-only field that shows "🔒 Locked" for hidden identity fields. */
@Composable
fun LockedField(label: String) {
    OutlinedTextField(
        value = "🔒 Locked",
        onValueChange = {},
        label = { Text(label) },
        enabled = false,
        readOnly = true,
        leadingIcon = { Icon(Icons.Default.Lock, contentDescription = "Locked") },
        modifier = Modifier.fillMaxWidth(),
        singleLine = true,
    )
}

