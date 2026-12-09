import SwiftUI

/// Tailscale Host connection status, APNs / Live Activity toggles, security guardrails, and appearance.
public struct HostSettingsView: View {
    @Bindable var store: CoveStore
    @Environment(\.covePalette) private var pal

    public init(store: CoveStore) {
        self.store = store
    }

    public var body: some View {
        VStack(spacing: 0) {
            HStack(alignment: .bottom) {
                Text("主机")
                    .font(.system(size: 28, weight: .bold))
                    .tracking(-0.6)
                    .foregroundStyle(pal.text)

                Spacer()

                Button {
                    store.showQRPairingSheet = true
                } label: {
                    Image(systemName: "qrcode.viewfinder")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(pal.text)
                        .frame(width: 36, height: 36)
                        .background(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .fill(pal.surface)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                                        .strokeBorder(pal.border, lineWidth: 1)
                                )
                        )
                }
                .buttonStyle(CovePressButtonStyle(pressedScale: 0.94))
                .accessibilityLabel("扫码配对")
            }
            .padding(.horizontal, 18)
            .padding(.top, 10)
            .padding(.bottom, 12)

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 0) {
                    hostHeroCard

                    sectionTitle("推送与灵动岛")
                    groupedCard {
                        toggleRow(
                            title: "PreToolUse 审批提醒",
                            subtitle: "命令阻塞时通过 APNs 立刻推送至锁屏",
                            isOn: $store.notifyApprovals
                        )
                        divider
                        toggleRow(
                            title: "灵动岛实时进度",
                            subtitle: "锁屏与灵动岛展示运行中与待审批计数",
                            isOn: $store.enableLiveActivities
                        )
                        .onChange(of: store.enableLiveActivities) { _, _ in
                            store.syncLiveActivity()
                        }
                        divider
                        VStack(alignment: .leading, spacing: 9) {
                            Text("通知通道")
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundStyle(pal.text)
                            CoveSegmented(options: PushChannel.allCases, selection: $store.pushChannel) { $0.title }
                        }
                        .padding(14)
                        divider
                        Button {
                            Task {
                                _ = await store.notifications.requestAuthorization()
                                store.triggerPreviewApprovalNotification()
                            }
                        } label: {
                            HStack {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("发送锁屏审批推送测试")
                                        .font(.system(size: 13.5, weight: .medium))
                                        .foregroundStyle(pal.text)
                                    Text("验证锁屏长按直接点「允许执行 / 拒绝」")
                                        .font(.system(size: 11.5))
                                        .foregroundStyle(pal.textMuted)
                                }
                                Spacer()
                                Image(systemName: "bell.badge")
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundStyle(pal.textSecondary)
                            }
                            .padding(14)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }

                    sectionTitle("安全与外观")
                    groupedCard {
                        toggleRow(
                            title: "Face ID 确认高危审批",
                            subtitle: "执行 force-push / rm 等命令前二次验证",
                            isOn: $store.requireFaceIDForApprovals
                        )
                        divider
                        VStack(alignment: .leading, spacing: 9) {
                            Text("外观模式")
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundStyle(pal.text)
                            CoveSegmented(options: AppThemeMode.allCases, selection: $store.themeMode) { $0.title }
                        }
                        .padding(14)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 108)
            }
        }
        .background(pal.stage)
    }

    @ViewBuilder
    private var hostHeroCard: some View {
        if let host = store.host {
            VStack(alignment: .leading, spacing: 12) {
                HStack(alignment: .top, spacing: 8) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(host.name)
                            .font(.system(size: 16.5, weight: .bold))
                            .foregroundStyle(pal.text)
                        Text(host.tailscaleHost)
                            .font(.system(size: 11.5, design: .monospaced))
                            .foregroundStyle(pal.textMuted)
                            .lineLimit(1)
                    }
                    Spacer()
                    let conn = store.connectionState
                    let badgeDot: Color = switch conn {
                    case .live: pal.success
                    case .reconnecting: pal.warning
                    case .offline, .disconnected: pal.danger
                    }
                    let badgeText: String = switch conn {
                    case .live: "实时在线"
                    case .reconnecting: "实时重连中"
                    case .offline, .disconnected: "连接中断"
                    }
                    let badgeBg: Color = switch conn {
                    case .live: pal.successBg
                    case .reconnecting: pal.warningBg
                    case .offline, .disconnected: pal.dangerBg
                    }
                    HStack(spacing: 5) {
                        Circle()
                            .fill(badgeDot)
                            .frame(width: 7, height: 7)
                        Text(badgeText)
                            .font(.system(size: 11, weight: .semibold))
                    }
                    .foregroundStyle(badgeDot)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 4)
                    .background(Capsule().fill(badgeBg))
                }

                HStack(spacing: 8) {
                    metricBox(label: "往返延迟", value: "\(host.latencyMs)ms", accent: pal.text, mono: true)
                    metricBox(
                        label: "实时通道",
                        value: host.sseConnected ? "SSE 已连接" : "重连中",
                        accent: host.sseConnected ? pal.success : pal.warning,
                        mono: false
                    )
                    metricBox(label: "cove serve", value: host.version, accent: pal.text, mono: true)
                }

                // Latency sparkline
                HStack {
                    Text(store.connectionState == .live ? "局域网实时通道正常" : (store.connectionState == .reconnecting ? "HTTP 可达，正在重连 SSE 实时推送…" : "正在尝试重新连接宿主机"))
                        .font(.system(size: 11))
                        .foregroundStyle(pal.textMuted)
                    Spacer()
                    Canvas { ctx, size in
                        let pts = host.latencyHistory
                        guard pts.count >= 2 else { return }
                        let minV = (pts.min() ?? 10) - 2
                        let maxV = (pts.max() ?? 24) + 2
                        let span = max(maxV - minV, 1)
                        var path = Path()
                        for (idx, val) in pts.enumerated() {
                            let x = size.width * CGFloat(idx) / CGFloat(pts.count - 1)
                            let y = size.height * (1.0 - CGFloat((val - minV) / span))
                            if idx == 0 { path.move(to: CGPoint(x: x, y: y)) }
                            else { path.addLine(to: CGPoint(x: x, y: y)) }
                        }
                        ctx.stroke(path, with: .color(store.connectionState == .live ? pal.success : (store.connectionState == .reconnecting ? pal.warning : pal.danger)), style: StrokeStyle(lineWidth: 1.8, lineCap: .round, lineJoin: .round))
                    }
                    .frame(width: 106, height: 18)
                }
                .padding(.horizontal, 11)
                .padding(.vertical, 8)
                .background(
                    RoundedRectangle(cornerRadius: 11, style: .continuous)
                        .fill(pal.surfaceMuted)
                        .overlay(
                            RoundedRectangle(cornerRadius: 11, style: .continuous)
                                .strokeBorder(pal.borderSubtle, lineWidth: 1)
                        )
                )

                HStack(spacing: 8) {
                    if store.connectionState != .live {
                        CovePrimaryButton("立即重连") {
                            Task { await store.reconnectNow() }
                        }
                    } else {
                        CovePrimaryButton("切换主机") {
                            store.showQRPairingSheet = true
                        }
                    }
                    CoveSecondaryButton("断开连接") {
                        store.disconnectHost()
                    }
                }
            }
            .padding(16)
            .background(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .fill(pal.surface)
                    .overlay(
                        RoundedRectangle(cornerRadius: 18, style: .continuous)
                            .strokeBorder(pal.border, lineWidth: 1)
                    )
                    .shadow(color: .black.opacity(pal.isDark ? 0.28 : 0.04), radius: 6, y: 2)
            )
        } else {
            VStack(alignment: .leading, spacing: 12) {
                HStack(spacing: 10) {
                    CoveLogoMark(size: 32)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("尚未连接宿主机")
                            .font(.system(size: 16, weight: .bold))
                            .foregroundStyle(pal.text)
                        Text("在同一 Wi-Fi 下运行 cove serve 后扫码或手动输入配对")
                            .font(.system(size: 12))
                            .foregroundStyle(pal.textSecondary)
                    }
                }
                CovePrimaryButton("连接局域网宿主机", systemImage: "qrcode.viewfinder") {
                    store.showQRPairingSheet = true
                }
            }
            .padding(16)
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
    }

    private func metricBox(label: String, value: String, accent: Color, mono: Bool) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label)
                .font(.system(size: 10.5))
                .foregroundStyle(pal.textMuted)
            Text(value)
                .font(mono ? .system(size: 13.5, weight: .bold, design: .monospaced) : .system(size: 13.5, weight: .bold))
                .foregroundStyle(accent)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, 10)
        .padding(.vertical, 9)
        .background(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(pal.surfaceMuted)
                .overlay(
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .strokeBorder(pal.borderSubtle, lineWidth: 1)
                )
        )
    }

    private func sectionTitle(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 12, weight: .semibold))
            .foregroundStyle(pal.textMuted)
            .padding(.horizontal, 4)
            .padding(.top, 16)
            .padding(.bottom, 8)
    }

    private func groupedCard<Content: View>(@ViewBuilder content: () -> Content) -> some View {
        VStack(spacing: 0, content: content)
            .background(
                RoundedRectangle(cornerRadius: 18, style: .continuous)
                    .fill(pal.surface)
                    .overlay(
                        RoundedRectangle(cornerRadius: 18, style: .continuous)
                            .strokeBorder(pal.border, lineWidth: 1)
                    )
                    .shadow(color: .black.opacity(pal.isDark ? 0.25 : 0.04), radius: 5, y: 2)
            )
    }

    private func toggleRow(title: String, subtitle: String, isOn: Binding<Bool>) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.system(size: 13.5, weight: .medium))
                    .foregroundStyle(pal.text)
                Text(subtitle)
                    .font(.system(size: 11.5))
                    .foregroundStyle(pal.textMuted)
            }
            Spacer()
            CoveSwitch(isOn: isOn)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
    }

    private var divider: some View {
        Rectangle()
            .fill(pal.borderSubtle)
            .frame(height: 1)
            .padding(.horizontal, 14)
    }
}
