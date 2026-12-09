import SwiftUI

/// Repository & Worktree overview tab grouped cleanly by Git repo.
public struct ProjectsView: View {
    @Bindable var store: CoveStore
    @Environment(\.covePalette) private var pal

    public init(store: CoveStore) {
        self.store = store
    }

    private struct RepoGroup: Identifiable {
        var id: String { name }
        let name: String
        let baseBranch: String
        let path: String?
        let threads: [AgentThread]
    }

    private var groupedRepos: [RepoGroup] {
        var order: [String] = []
        var threadsByName: [String: [AgentThread]] = [:]
        var metaByName: [String: HostRepo] = [:]

        for repo in store.repos {
            if metaByName[repo.name] == nil {
                order.append(repo.name)
                metaByName[repo.name] = repo
            }
        }
        for thread in store.threads {
            if threadsByName[thread.repoName] == nil && metaByName[thread.repoName] == nil {
                order.append(thread.repoName)
            }
            threadsByName[thread.repoName, default: []].append(thread)
        }
        return order.map { name in
            let meta = metaByName[name]
            return RepoGroup(
                name: name,
                baseBranch: meta?.baseBranch ?? threadsByName[name]?.first?.baseBranch ?? "main",
                path: meta?.path,
                threads: threadsByName[name] ?? []
            )
        }
    }

    public var body: some View {
        VStack(spacing: 0) {
            HStack(alignment: .bottom) {
                Text("仓库")
                    .font(.system(size: 28, weight: .bold))
                    .tracking(-0.6)
                    .foregroundStyle(pal.text)

                Spacer()

                Button {
                    if store.isLiveMode {
                        store.showNewTaskSheet = true
                    } else {
                        store.showQRPairingSheet = true
                    }
                } label: {
                    Image(systemName: "plus")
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
                .accessibilityLabel("新建 Worktree")
            }
            .padding(.horizontal, 18)
            .padding(.top, 10)
            .padding(.bottom, 12)

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 0) {
                    if !store.isLiveMode {
                        VStack(spacing: 12) {
                            Image(systemName: "folder.badge.questionmark")
                                .font(.system(size: 28, weight: .light))
                                .foregroundStyle(pal.textMuted)
                            Text("尚未连接宿主机")
                                .font(.system(size: 15.5, weight: .semibold))
                                .foregroundStyle(pal.text)
                            Text("连接局域网宿主机后，这里会同步电脑端已打开的所有 Git 仓库与 Worktree。")
                                .font(.system(size: 12.5))
                                .foregroundStyle(pal.textSecondary)
                                .multilineTextAlignment(.center)
                            CovePrimaryButton("连接局域网宿主机", systemImage: "qrcode.viewfinder") {
                                store.showQRPairingSheet = true
                            }
                            .padding(.top, 4)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.horizontal, 22)
                        .padding(.vertical, 30)
                        .background(
                            RoundedRectangle(cornerRadius: 18, style: .continuous)
                                .fill(pal.surface)
                                .overlay(
                                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                                        .strokeBorder(pal.border, lineWidth: 1)
                                )
                        )
                        .padding(.top, 12)
                    } else if groupedRepos.isEmpty {
                        VStack(spacing: 10) {
                            Image(systemName: "folder")
                                .font(.system(size: 26, weight: .light))
                                .foregroundStyle(pal.textMuted)
                            Text("暂无已注册仓库")
                                .font(.system(size: 15, weight: .semibold))
                                .foregroundStyle(pal.text)
                            Text("点击右上角「+」可直接在手机上浏览电脑目录并启动任务。")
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
                        .padding(.top, 12)
                    } else {
                        ForEach(groupedRepos) { group in
                            HStack(alignment: .firstTextBaseline) {
                                Text(group.name)
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundStyle(pal.text)
                                Spacer()
                                Text("\(group.baseBranch) · \(group.threads.count) 会话")
                                    .font(.system(size: 11.5, design: .monospaced))
                                    .foregroundStyle(pal.textMuted)
                            }
                            .padding(.horizontal, 4)
                            .padding(.top, 14)
                            .padding(.bottom, 8)

                            VStack(spacing: 0) {
                                if group.threads.isEmpty {
                                    HStack(spacing: 10) {
                                        Image(systemName: "folder")
                                            .font(.system(size: 14))
                                            .foregroundStyle(pal.textMuted)
                                        Text(group.path ?? "暂无活跃会话")
                                            .font(.system(size: 11.5, design: .monospaced))
                                            .foregroundStyle(pal.textMuted)
                                            .lineLimit(1)
                                            .truncationMode(.middle)
                                        Spacer()
                                    }
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 13)
                                } else {
                                    ForEach(Array(group.threads.enumerated()), id: \.element.id) { index, thread in
                                        Button {
                                            store.openThread(id: thread.id)
                                        } label: {
                                            HStack(spacing: 11) {
                                                ProviderAvatarBadge(provider: thread.provider, status: thread.status, size: 30)
                                                VStack(alignment: .leading, spacing: 2) {
                                                    Text(thread.branch)
                                                        .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                                                        .foregroundStyle(pal.text)
                                                        .lineLimit(1)
                                                    Text(thread.title)
                                                        .font(.system(size: 12))
                                                        .foregroundStyle(pal.textSecondary)
                                                        .lineLimit(1)
                                                }
                                                Spacer(minLength: 6)
                                                if thread.added > 0 || thread.deleted > 0 {
                                                    HStack(spacing: 4) {
                                                        Text("+\(thread.added)").foregroundStyle(pal.success)
                                                        Text("-\(thread.deleted)").foregroundStyle(pal.danger)
                                                    }
                                                    .font(.system(size: 11, weight: .semibold, design: .monospaced))
                                                }
                                            }
                                            .padding(.horizontal, 14)
                                            .padding(.vertical, 12)
                                            .contentShape(Rectangle())
                                        }
                                        .buttonStyle(.plain)

                                        if index < group.threads.count - 1 {
                                            Rectangle()
                                                .fill(pal.borderSubtle)
                                                .frame(height: 1)
                                                .padding(.leading, 54)
                                                .padding(.trailing, 14)
                                        }
                                    }
                                }
                            }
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
    }
}
