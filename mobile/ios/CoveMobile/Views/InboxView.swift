import SwiftUI
import UIKit

/// Inbox-first primary mobile view: pinned PreToolUse approval gates at top,
/// sliding segmented filter, and calm grouped-inset thread rows.
public struct InboxView: View {
    @Bindable var store: CoveStore
    @Environment(\.covePalette) private var pal

    @State private var openSwipeRowID: String? = nil
    @State private var pendingDeleteThread: AgentThread? = nil

    public init(store: CoveStore) {
        self.store = store
    }

    public var body: some View {
        VStack(spacing: 0) {
            // Top Large Title + Tailscale live status badge
            HStack(alignment: .bottom, spacing: 10) {
                Text("收件箱")
                    .font(.system(size: 28, weight: .bold))
                    .tracking(-0.6)
                    .foregroundStyle(pal.text)

                Spacer()

                Button {
                    switch store.connectionState {
                    case .disconnected:
                        store.showQRPairingSheet = true
                    case .reconnecting, .offline:
                        Task { await store.reconnectNow() }
                    case .live:
                        withAnimation(CoveMotion.spring) {
                            store.activeTab = .host
                        }
                    }
                } label: {
                    let conn = store.connectionState
                    let dotColor: Color = switch conn {
                    case .live: pal.success
                    case .reconnecting: pal.warning
                    case .offline: pal.danger
                    case .disconnected: pal.borderStrong
                    }
                    let pillText: String = switch conn {
                    case .live:
                        store.host.map { "\($0.name) · \($0.latencyMs)ms" } ?? "已连接"
                    case .reconnecting:
                        "实时重连中…"
                    case .offline:
                        "宿主机离线"
                    case .disconnected:
                        "未连接 · 点击配对"
                    }
                    let textColor: Color = switch conn {
                    case .reconnecting: pal.warning
                    case .offline: pal.danger
                    case .live, .disconnected: pal.textSecondary
                    }
                    HStack(spacing: 6) {
                        Circle()
                            .fill(dotColor)
                            .frame(width: 7, height: 7)
                            .opacity(conn == .reconnecting ? 0.9 : 1)
                        Text(pillText)
                            .font(.system(size: 11.5, weight: .medium, design: .monospaced))
                            .foregroundStyle(textColor)
                            .lineLimit(1)
                    }
                    .padding(.horizontal, 11)
                    .frame(height: 30)
                    .background(
                        Capsule()
                            .fill(pal.surface)
                            .overlay(
                                Capsule().strokeBorder(
                                    conn == .reconnecting ? pal.warningBorder : pal.border,
                                    lineWidth: 1
                                )
                            )
                    )
                    .shadow(color: .black.opacity(pal.isDark ? 0.25 : 0.04), radius: 3, y: 1)
                }
                .buttonStyle(CovePressButtonStyle(pressedScale: 0.96))
            }
            .padding(.horizontal, 18)
            .padding(.top, 10)
            .padding(.bottom, 12)

            // Pinned top segmented filter stays fixed while scrolling the thread list
            if store.isLiveMode {
                CoveSegmented(
                    options: InboxFilter.allCases,
                    selection: $store.inboxFilter
                ) { filter in
                    switch filter {
                    case .all: "全部 (\(store.threads.count))"
                    case .active: "活跃中 (\(store.runningThreadCount))"
                    case .ready: "已完成 (\(store.readyThreadCount))"
                    }
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 10)
                .background(pal.stage)
                .overlay(alignment: .bottom) {
                    Rectangle().fill(pal.borderSubtle).frame(height: 1)
                }
            }

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 0) {
                    if !store.isLiveMode {
                        unpairedHeroCard
                            .padding(.top, 12)
                    } else {
                        // Pending or recently resolved approval gates
                        approvalsSection
                            .padding(.top, 10)

                        // Active threads group
                        if !store.filteredActiveThreads.isEmpty {
                            sectionHeader(title: "活跃会话", count: store.filteredActiveThreads.count)
                            groupedThreadList(store.filteredActiveThreads)
                        }

                        // Ready threads group
                        if !store.filteredReadyThreads.isEmpty {
                            sectionHeader(title: "最近完成", count: store.filteredReadyThreads.count)
                            groupedThreadList(store.filteredReadyThreads)
                        }

                        if store.filteredActiveThreads.isEmpty && store.filteredReadyThreads.isEmpty {
                            emptyThreadsCard
                                .padding(.top, 18)
                        }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 108)
            }
            .refreshable {
                await store.refreshSnapshot(forceDiffs: true)
            }
        }
        .background(pal.stage)
        .confirmationDialog(
            pendingDeleteThread.map { "删除会话「\($0.title)」？" } ?? "删除会话",
            isPresented: Binding(
                get: { pendingDeleteThread != nil },
                set: { if !$0 { pendingDeleteThread = nil } }
            ),
            titleVisibility: .visible
        ) {
            if let target = pendingDeleteThread {
                Button("仅删除会话", role: .destructive) {
                    let tid = target.id
                    pendingDeleteThread = nil
                    Task { await store.deleteThread(threadID: tid, removeWorktree: false) }
                }
                if target.workspace == "worktree" {
                    Button("删除会话并移除 Worktree", role: .destructive) {
                        let tid = target.id
                        pendingDeleteThread = nil
                        Task { await store.deleteThread(threadID: tid, removeWorktree: true) }
                    }
                }
                Button("取消", role: .cancel) {
                    pendingDeleteThread = nil
                }
            }
        } message: {
            if let target = pendingDeleteThread {
                Text(target.workspace == "worktree" ? "可选择保留本地分支文件，或连同 Worktree 目录一并清理。" : "删除后将同步移除电脑端该会话记录。")
            }
        }
    }

    @ViewBuilder
    private var approvalsSection: some View {
        let pending = store.pendingApprovals
        if !pending.isEmpty {
            HStack {
                Text("需要你批准")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(pal.textMuted)
                Spacer()
                HStack(spacing: 4) {
                    Image(systemName: "hand.raised")
                        .font(.system(size: 10, weight: .semibold))
                    Text("\(pending.count) 条阻塞")
                        .font(.system(size: 11, weight: .semibold))
                }
                .foregroundStyle(pal.warning)
                .padding(.horizontal, 8.5)
                .padding(.vertical, 3.5)
                .background(Capsule().fill(pal.warningBg))
            }
            .padding(.horizontal, 4)
            .padding(.top, 2)
            .padding(.bottom, 8)

            ForEach(pending) { gate in
                ApprovalGateHeroCard(
                    gate: gate,
                    onDecision: { decision in
                        store.resolveApproval(id: gate.id, decision: decision)
                    }
                )
                .padding(.bottom, 10)
            }
        } else if let resolved = store.approvals.first(where: { !$0.isPending }) {
            ResolvedApprovalBar(gate: resolved) {
                store.undoApproval(id: resolved.id)
            }
            .padding(.bottom, 10)
        }
    }

    private func sectionHeader(title: String, count: Int) -> some View {
        HStack {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(pal.textMuted)
            Spacer()
            Text("\(count)")
                .font(.system(size: 11.5, weight: .medium, design: .monospaced))
                .foregroundStyle(pal.textMuted)
        }
        .padding(.horizontal, 4)
        .padding(.top, 14)
        .padding(.bottom, 8)
    }

    private func groupedThreadList(_ items: [AgentThread]) -> some View {
        VStack(spacing: 0) {
            ForEach(Array(items.enumerated()), id: \.element.id) { index, thread in
                CoveSwipeDeleteRow(
                    rowID: thread.id,
                    openRowID: $openSwipeRowID,
                    onTapRow: {
                        store.openThread(id: thread.id)
                    },
                    onDelete: {
                        pendingDeleteThread = thread
                    }
                ) {
                    threadRow(thread)
                }
                .contextMenu {
                    Button {
                        store.openThread(id: thread.id, tab: .chat)
                    } label: {
                        Label("打开对话", systemImage: "bubble.left")
                    }
                    Button {
                        store.openThread(id: thread.id, tab: .diff)
                    } label: {
                        Label("审查代码变更", systemImage: "doc.text.magnifyingglass")
                    }
                    Button {
                        UIPasteboard.general.string = thread.branch
                        store.showToast(title: "已复制分支名", subtitle: thread.branch)
                    } label: {
                        Label("复制分支名", systemImage: "doc.on.doc")
                    }
                    Divider()
                    Button(role: .destructive) {
                        pendingDeleteThread = thread
                    } label: {
                        Label("删除会话", systemImage: "trash")
                    }
                }

                if index < items.count - 1 {
                    Rectangle()
                        .fill(pal.borderSubtle)
                        .frame(height: 1)
                        .padding(.leading, 56)
                        .padding(.trailing, 14)
                }
            }
        }
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(pal.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .strokeBorder(pal.border, lineWidth: 1)
                )
                .shadow(color: .black.opacity(pal.isDark ? 0.28 : 0.04), radius: 6, y: 2)
        )
    }

    private func threadRow(_ thread: AgentThread) -> some View {
        HStack(alignment: .top, spacing: 11) {
            ProviderAvatarBadge(provider: thread.provider, status: thread.status, size: 32)
                .padding(.top, 1)

            VStack(alignment: .leading, spacing: 4) {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Text(thread.title)
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundStyle(pal.text)
                        .lineLimit(1)
                    Spacer(minLength: 4)
                    Text(thread.timeLabel)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(pal.textMuted)
                }

                if thread.status == .running {
                    CoveTextShimmer(thread.snippet, font: .system(size: 12))
                } else {
                    Text(thread.snippet)
                        .font(.system(size: 12))
                        .foregroundStyle(pal.textSecondary)
                        .lineLimit(1)
                }

                HStack(spacing: 6) {
                    Text("\(thread.repoName) / \(thread.branch)")
                        .font(.system(size: 10.5, weight: .medium, design: .monospaced))
                        .foregroundStyle(pal.textSecondary)
                        .lineLimit(1)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(
                            RoundedRectangle(cornerRadius: 6, style: .continuous)
                                .fill(pal.surfaceMuted)
                        )

                    Spacer(minLength: 4)

                    if thread.added > 0 || thread.deleted > 0 {
                        HStack(spacing: 4) {
                            Text("+\(thread.added)")
                                .foregroundStyle(pal.success)
                            Text("-\(thread.deleted)")
                                .foregroundStyle(pal.danger)
                        }
                        .font(.system(size: 11, weight: .semibold, design: .monospaced))
                    }

                    if thread.status != .ready || thread.prNumber != nil {
                        CoveStatusPill(status: thread.status, prNumber: thread.prNumber)
                    }
                }
                .padding(.top, 3)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 13)
        .contentShape(Rectangle())
    }

    private var unpairedHeroCard: some View {
        VStack(spacing: 14) {
            CoveLogoMark(size: 48)
            VStack(spacing: 5) {
                Text("连接你的电脑端 Cove")
                    .font(.system(size: 17, weight: .bold))
                    .foregroundStyle(pal.text)
                Text("在局域网内的 Mac 终端运行 cove serve，扫码或输入地址配对后即可实时监控 Agent、远程审批与审查代码变更。")
                    .font(.system(size: 13))
                    .foregroundStyle(pal.textSecondary)
                    .multilineTextAlignment(.center)
                    .lineSpacing(3)
            }
            CovePrimaryButton("连接局域网宿主机", systemImage: "qrcode.viewfinder") {
                store.showQRPairingSheet = true
            }
            .padding(.top, 4)
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 22)
        .padding(.vertical, 28)
        .background(
            RoundedRectangle(cornerRadius: 20, style: .continuous)
                .fill(pal.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 20, style: .continuous)
                        .strokeBorder(pal.border, lineWidth: 1)
                )
        )
    }

    private var emptyThreadsCard: some View {
        VStack(spacing: 10) {
            Image(systemName: "tray")
                .font(.system(size: 26, weight: .light))
                .foregroundStyle(pal.textMuted)
            Text(store.threads.isEmpty ? "还没有会话记录" : "当前筛选下没有会话")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(pal.text)
            Text(store.threads.isEmpty ? "点击右下角「+」即可在宿主机快速派发一个 Agent 任务。" : "切换上方筛选或下拉刷新宿主机状态。")
                .font(.system(size: 12.5))
                .foregroundStyle(pal.textSecondary)
                .multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 20)
        .padding(.vertical, 32)
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(pal.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .strokeBorder(pal.border, lineWidth: 1)
                )
        )
    }
}

/// Reusable 3-action PreToolUse Approval Gate Card shared between Inbox and Thread Detail.
public struct ApprovalGateHeroCard: View {
    public let gate: ApprovalGate
    public let onDecision: (ApprovalDecision) -> Void
    @Environment(\.covePalette) private var pal

    public init(gate: ApprovalGate, onDecision: @escaping (ApprovalDecision) -> Void) {
        self.gate = gate
        self.onDecision = onDecision
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 11) {
            HStack(spacing: 8) {
                ProviderAvatarBadge(provider: gate.provider, status: .waiting, size: 30)
                VStack(alignment: .leading, spacing: 1.5) {
                    Text("\(gate.provider.displayName) 请求执行命令")
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundStyle(pal.text)
                        .lineLimit(1)
                    Text("\(gate.repoName) · \(gate.branch)")
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(pal.textMuted)
                        .lineLimit(1)
                }
                Spacer(minLength: 6)
                Text(gate.toolName)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(pal.warning)
                    .padding(.horizontal, 8.5)
                    .padding(.vertical, 3.5)
                    .background(Capsule().fill(pal.warningBg))
            }

            VStack(alignment: .leading, spacing: 7) {
                Text("$ \(gate.command)")
                    .font(.system(size: 12, design: .monospaced))
                    .foregroundStyle(pal.text)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)

                Rectangle()
                    .fill(pal.borderSubtle)
                    .frame(height: 1)

                HStack {
                    Text("工作目录: \(gate.worktreeRelativePath)")
                        .lineLimit(1)
                    Spacer()
                    Text(gate.timestampText)
                }
                .font(.system(size: 11))
                .foregroundStyle(pal.textMuted)
            }
            .padding(11)
            .background(
                RoundedRectangle(cornerRadius: 13, style: .continuous)
                    .fill(pal.codeBg)
                    .overlay(
                        RoundedRectangle(cornerRadius: 13, style: .continuous)
                            .strokeBorder(pal.borderSubtle, lineWidth: 1)
                    )
            )

            HStack(spacing: 8) {
                CoveSecondaryButton("拒绝") {
                    onDecision(.denied)
                }
                CoveSecondaryButton("始终允许") {
                    onDecision(.alwaysAllowed)
                }
                CovePrimaryButton("允许", systemImage: "checkmark") {
                    onDecision(.approved)
                }
            }
        }
        .padding(15)
        .background(
            RoundedRectangle(cornerRadius: 20, style: .continuous)
                .fill(pal.surface)
                .overlay(alignment: .top) {
                    Rectangle()
                        .fill(pal.warning.opacity(0.85))
                        .frame(height: 2.5)
                }
                .clipShape(RoundedRectangle(cornerRadius: 20, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 20, style: .continuous)
                        .strokeBorder(pal.warningBorder, lineWidth: 1)
                )
                .shadow(color: pal.warning.opacity(pal.isDark ? 0.10 : 0.08), radius: 12, y: 4)
        )
        .transition(.opacity.combined(with: .offset(y: -4)))
    }
}

public struct ResolvedApprovalBar: View {
    public let gate: ApprovalGate
    public let onUndo: () -> Void
    @Environment(\.covePalette) private var pal

    public init(gate: ApprovalGate, onUndo: @escaping () -> Void) {
        self.gate = gate
        self.onUndo = onUndo
    }

    public var body: some View {
        let isDenied = gate.decision == .denied
        let label = gate.decision == .alwaysAllowed ? "✓ 已始终允许" : isDenied ? "已拒绝" : "✓ 已允许"

        HStack(spacing: 8) {
            Text(label)
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(isDenied ? pal.danger : pal.success)
                .padding(.horizontal, 8)
                .padding(.vertical, 3.5)
                .background(Capsule().fill(isDenied ? pal.dangerBg : pal.successBg))

            Text(gate.command)
                .font(.system(size: 11.5, design: .monospaced))
                .foregroundStyle(pal.textSecondary)
                .lineLimit(1)

            Spacer(minLength: 4)

            Button("撤销", action: onUndo)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(pal.textMuted)
                .buttonStyle(.plain)
        }
        .padding(.horizontal, 13)
        .padding(.vertical, 10)
        .background(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .fill(pal.surface)
                .overlay(
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .strokeBorder(pal.border, lineWidth: 1)
                )
        )
        .transition(.opacity.combined(with: .offset(y: -4)))
    }
}
