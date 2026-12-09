import SwiftUI

/// Bottom sheet for launching a new Agent task in an isolated Git worktree, main repo,
/// arbitrary Mac directory, or repo-free quick chat.
public struct NewTaskSheet: View {
    @Bindable var store: CoveStore
    @Environment(\.dismiss) private var dismiss
    @Environment(\.covePalette) private var pal

    @State private var draft = NewTaskDraft()
    @State private var showDirectoryPicker = false
    @State private var isSubmitting = false

    public init(store: CoveStore) {
        self.store = store
    }

    private var availableAgents: [HostAgent] {
        store.enabledAgents
    }

    private var hasPrompt: Bool {
        !draft.prompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var primaryButtonTitle: String {
        if isSubmitting { return "正在创建…" }
        switch draft.workspaceMode {
        case .worktree: return hasPrompt ? "创建 Worktree 并启动" : "创建 Worktree 空会话"
        case .mainRepo: return hasPrompt ? "在主目录启动" : "在主目录创建空会话"
        case .quick: return hasPrompt ? "开始快速对话" : "创建空白对话"
        }
    }

    private var canSubmit: Bool {
        guard !isSubmitting else { return false }
        if draft.workspaceMode == .quick { return true }
        return !draft.repoPath.isEmpty || !draft.repoName.isEmpty
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("快速派活")
                    .font(.system(size: 18, weight: .bold))
                    .foregroundStyle(pal.text)
                Spacer()
                Button {
                    dismiss()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 14, weight: .bold))
                        .foregroundStyle(pal.textSecondary)
                        .frame(width: 32, height: 32)
                        .background(Circle().fill(pal.surfaceMuted))
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 18)
            .padding(.top, 20)
            .padding(.bottom, 14)

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 16) {
                    // Workspace mode
                    VStack(alignment: .leading, spacing: 7) {
                        fieldLabel(draft.workspaceMode == .quick ? "工作区模式" : "工作区（基于 \(draft.baseBranch)）")
                        CoveSegmented(options: WorkspaceMode.allCases, selection: $draft.workspaceMode) { $0.title }
                    }

                    // Target repo dropdown & remote Mac directory picker
                    if draft.workspaceMode != .quick {
                        VStack(alignment: .leading, spacing: 8) {
                            fieldLabel("目标仓库 / 电脑目录")

                            Menu {
                                if !store.repos.isEmpty {
                                    Section("已有项目") {
                                        ForEach(store.repos) { repo in
                                            let isSelected = draft.repoPath == repo.path || (draft.repoPath.isEmpty && draft.repoName == repo.name)
                                            Button {
                                                withAnimation(CoveMotion.fast) {
                                                    draft.repoName = repo.name
                                                    draft.repoPath = repo.path
                                                    draft.baseBranch = repo.baseBranch
                                                }
                                            } label: {
                                                if isSelected {
                                                    Label(repo.name, systemImage: "checkmark")
                                                } else {
                                                    Label(repo.name, systemImage: "folder")
                                                }
                                            }
                                        }
                                    }
                                    Divider()
                                }

                                Button {
                                    showDirectoryPicker = true
                                } label: {
                                    Label("选择电脑其他目录…", systemImage: "folder.badge.plus")
                                }
                            } label: {
                                HStack(spacing: 10) {
                                    Image(systemName: "folder.fill")
                                        .font(.system(size: 14))
                                        .foregroundStyle(draft.repoName.isEmpty ? pal.textMuted : pal.text)

                                    VStack(alignment: .leading, spacing: 1.5) {
                                        Text(draft.repoName.isEmpty ? "选择项目或电脑目录" : draft.repoName)
                                            .font(.system(size: 14, weight: .semibold))
                                            .foregroundStyle(draft.repoName.isEmpty ? pal.textMuted : pal.text)
                                            .lineLimit(1)
                                        if !draft.repoPath.isEmpty {
                                            Text(abbreviatedPath(draft.repoPath))
                                                .font(.system(size: 11, design: .monospaced))
                                                .foregroundStyle(pal.textMuted)
                                                .lineLimit(1)
                                                .truncationMode(.middle)
                                        }
                                    }

                                    Spacer(minLength: 4)

                                    Image(systemName: "chevron.up.chevron.down")
                                        .font(.system(size: 12, weight: .semibold))
                                        .foregroundStyle(pal.textMuted)
                                }
                                .padding(.horizontal, 13)
                                .padding(.vertical, 10)
                                .frame(maxWidth: .infinity, minHeight: 48, alignment: .leading)
                                .background(
                                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                                        .fill(pal.background)
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 12, style: .continuous)
                                                .strokeBorder(pal.border, lineWidth: 1)
                                        )
                                )
                            }
                            .buttonStyle(.plain)
                        }
                    }

                    // Agent selector synced with desktop Cove's enabled agents
                    VStack(alignment: .leading, spacing: 8) {
                        fieldLabel("Agent 引擎（与电脑端同步）")
                        LazyVGrid(columns: [GridItem(.flexible(), spacing: 8), GridItem(.flexible(), spacing: 8)], spacing: 8) {
                            ForEach(availableAgents) { agent in
                                let selected = draft.provider == agent.provider
                                Button {
                                    withAnimation(CoveMotion.fast) {
                                        draft.provider = agent.provider
                                    }
                                } label: {
                                    HStack(spacing: 8) {
                                        ProviderBrandIcon(provider: agent.provider, size: 16)
                                        VStack(alignment: .leading, spacing: 1) {
                                            Text(agent.label)
                                                .font(.system(size: 12.5, weight: selected ? .semibold : .medium))
                                                .foregroundStyle(selected ? pal.text : pal.textSecondary)
                                                .lineLimit(1)
                                        }
                                        Spacer(minLength: 2)
                                        if agent.installed {
                                            Circle()
                                                .fill(pal.success)
                                                .frame(width: 6, height: 6)
                                        }
                                    }
                                    .padding(.horizontal, 12)
                                    .frame(maxWidth: .infinity, minHeight: 42)
                                    .background(
                                        RoundedRectangle(cornerRadius: 11, style: .continuous)
                                            .fill(selected ? pal.surfaceMuted : pal.background)
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 11, style: .continuous)
                                                    .strokeBorder(selected ? pal.text : pal.border, lineWidth: 1)
                                            )
                                    )
                                }
                                .buttonStyle(CovePressButtonStyle(pressedScale: 0.97))
                            }
                        }
                    }

                    // Task prompt (optional)
                    VStack(alignment: .leading, spacing: 7) {
                        fieldLabel("任务指令（可选）")
                        TextEditor(text: $draft.prompt)
                            .font(.system(size: 14))
                            .foregroundStyle(pal.text)
                            .scrollContentBackground(.hidden)
                            .padding(10)
                            .frame(minHeight: 112, maxHeight: 160)
                            .background(
                                RoundedRectangle(cornerRadius: 14, style: .continuous)
                                    .fill(pal.background)
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 14, style: .continuous)
                                            .strokeBorder(pal.border, lineWidth: 1)
                                    )
                            )
                            .overlay(alignment: .topLeading) {
                                if draft.prompt.isEmpty {
                                    Text("可选：输入指令立即执行；留空则仅创建空会话，进聊天页再发…")
                                        .font(.system(size: 13.5))
                                        .foregroundStyle(pal.textMuted)
                                        .padding(.horizontal, 14)
                                        .padding(.vertical, 18)
                                        .allowsHitTesting(false)
                                }
                            }
                    }
                }
                .padding(.horizontal, 18)
                .padding(.bottom, 16)
            }

            VStack(spacing: 0) {
                CovePrimaryButton(primaryButtonTitle, minHeight: 50) {
                    guard canSubmit else { return }
                    let payload = draft
                    isSubmitting = true
                    Task {
                        await store.createNewTask(payload)
                        isSubmitting = false
                    }
                }
                .opacity(canSubmit ? 1.0 : 0.45)
                .disabled(!canSubmit)
            }
            .padding(.horizontal, 18)
            .padding(.top, 10)
            .padding(.bottom, 16)
        }
        .background(pal.surface.ignoresSafeArea())
        .onAppear {
            if draft.repoPath.isEmpty, let firstRepo = store.repos.first {
                draft.repoName = firstRepo.name
                draft.repoPath = firstRepo.path
                draft.baseBranch = firstRepo.baseBranch
            }
            if let firstAgent = availableAgents.first {
                draft.provider = firstAgent.provider
            }
        }
        .sheet(isPresented: $showDirectoryPicker) {
            HostDirectoryPickerSheet(store: store, initialPath: draft.repoPath) { pickedPath in
                draft.repoPath = pickedPath
                draft.repoName = URL(fileURLWithPath: pickedPath).lastPathComponent
                if let matched = store.repos.first(where: { $0.path == pickedPath }) {
                    draft.baseBranch = matched.baseBranch
                }
            }
            .presentationDetents([.large])
            .presentationDragIndicator(.visible)
            .presentationCornerRadius(28)
        }
    }

    private func fieldLabel(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 11.5, weight: .semibold))
            .foregroundStyle(pal.textMuted)
    }

    private func abbreviatedPath(_ path: String) -> String {
        let parts = path.split(separator: "/")
        if parts.count >= 2 && parts[0] == "Users" {
            return "~/" + parts.dropFirst(2).joined(separator: "/")
        }
        return path
    }
}

/// Remote host directory browser powered by `GET /api/v1/fs/list`.
private struct HostDirectoryPickerSheet: View {
    @Bindable var store: CoveStore
    let initialPath: String
    let onSelect: (String) -> Void

    @Environment(\.dismiss) private var dismiss
    @Environment(\.covePalette) private var pal

    @State private var listing: HostDirListing?
    @State private var isLoading = false
    @State private var errorMessage: String?

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Text("选择电脑目录")
                    .font(.system(size: 17, weight: .bold))
                    .foregroundStyle(pal.text)
                Spacer()
                Button {
                    dismiss()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 13.5, weight: .bold))
                        .foregroundStyle(pal.textSecondary)
                        .frame(width: 30, height: 30)
                        .background(Circle().fill(pal.surfaceMuted))
                }
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 18)
            .padding(.top, 18)
            .padding(.bottom, 10)

            // Current path breadcrumb bar
            HStack(spacing: 8) {
                if let parent = listing?.parentPath, !parent.isEmpty {
                    Button {
                        Task { await load(path: parent) }
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "chevron.left")
                                .font(.system(size: 11, weight: .bold))
                            Text("上级")
                                .font(.system(size: 12, weight: .semibold))
                        }
                        .foregroundStyle(pal.text)
                        .padding(.horizontal, 10)
                        .frame(height: 30)
                        .background(
                            Capsule()
                                .fill(pal.background)
                                .overlay(Capsule().strokeBorder(pal.border, lineWidth: 1))
                        )
                    }
                    .buttonStyle(CovePressButtonStyle(pressedScale: 0.96))
                }

                Text(listing?.currentPath ?? (initialPath.isEmpty ? "~" : initialPath))
                    .font(.system(size: 11.5, design: .monospaced))
                    .foregroundStyle(pal.textSecondary)
                    .lineLimit(1)
                    .truncationMode(.head)

                Spacer(minLength: 4)

                if listing?.isGitRepo == true {
                    Text("Git")
                        .font(.system(size: 10.5, weight: .bold, design: .monospaced))
                        .foregroundStyle(pal.success)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 3)
                        .background(Capsule().fill(pal.successBg))
                }
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 10)
            .overlay(alignment: .bottom) {
                Rectangle().fill(pal.borderSubtle).frame(height: 1)
            }

            if isLoading && listing == nil {
                VStack(spacing: 10) {
                    Spacer()
                    ProgressView()
                    Text("正在读取宿主机目录…")
                        .font(.system(size: 13))
                        .foregroundStyle(pal.textMuted)
                    Spacer()
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let errorMessage {
                VStack(spacing: 12) {
                    Spacer()
                    Image(systemName: "exclamationmark.triangle")
                        .font(.system(size: 26, weight: .light))
                        .foregroundStyle(pal.warning)
                    Text(errorMessage)
                        .font(.system(size: 13))
                        .foregroundStyle(pal.textSecondary)
                        .multilineTextAlignment(.center)
                    CoveSecondaryButton("重试") {
                        Task { await load(path: listing?.currentPath ?? "") }
                    }
                    .frame(width: 140)
                    Spacer()
                }
                .padding(.horizontal, 24)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ScrollView(showsIndicators: false) {
                    LazyVStack(spacing: 0) {
                        let entries = listing?.entries ?? []
                        if entries.isEmpty {
                            Text("此目录下没有子文件夹")
                                .font(.system(size: 13))
                                .foregroundStyle(pal.textMuted)
                                .padding(.vertical, 40)
                        } else {
                            ForEach(entries) { entry in
                                HStack(spacing: 10) {
                                    Button {
                                        Task { await load(path: entry.path) }
                                    } label: {
                                        HStack(spacing: 10) {
                                            Image(systemName: entry.isGitRepo ? "folder.fill" : "folder")
                                                .font(.system(size: 15))
                                                .foregroundStyle(entry.isGitRepo ? pal.text : pal.textMuted)
                                            Text(entry.name)
                                                .font(.system(size: 14, weight: entry.isGitRepo ? .semibold : .regular))
                                                .foregroundStyle(pal.text)
                                                .lineLimit(1)
                                            if entry.isGitRepo {
                                                Text("git")
                                                    .font(.system(size: 10, weight: .semibold, design: .monospaced))
                                                    .foregroundStyle(pal.success)
                                                    .padding(.horizontal, 6)
                                                    .padding(.vertical, 2)
                                                    .background(Capsule().fill(pal.successBg))
                                            }
                                            Spacer()
                                            Image(systemName: "chevron.right")
                                                .font(.system(size: 11, weight: .semibold))
                                                .foregroundStyle(pal.textMuted)
                                        }
                                        .padding(.vertical, 12)
                                        .contentShape(Rectangle())
                                    }
                                    .buttonStyle(.plain)

                                    Button {
                                        onSelect(entry.path)
                                        dismiss()
                                    } label: {
                                        Text("选择")
                                            .font(.system(size: 11.5, weight: .semibold))
                                            .foregroundStyle(pal.text)
                                            .padding(.horizontal, 10)
                                            .frame(height: 28)
                                            .background(
                                                Capsule()
                                                    .fill(pal.background)
                                                    .overlay(Capsule().strokeBorder(pal.border, lineWidth: 1))
                                            )
                                    }
                                    .buttonStyle(CovePressButtonStyle(pressedScale: 0.95))
                                }
                                .padding(.horizontal, 18)

                                Rectangle()
                                    .fill(pal.borderSubtle)
                                    .frame(height: 1)
                                    .padding(.leading, 44)
                            }
                        }
                    }
                    .padding(.bottom, 16)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }

            if let cur = listing?.currentPath, !cur.isEmpty {
                VStack(spacing: 0) {
                    Rectangle().fill(pal.borderSubtle).frame(height: 1)
                    CovePrimaryButton("使用当前目录（\(URL(fileURLWithPath: cur).lastPathComponent)）", minHeight: 46) {
                        onSelect(cur)
                        dismiss()
                    }
                    .padding(.horizontal, 18)
                    .padding(.vertical, 12)
                }
                .background(pal.surface)
            }
        }
        .background(pal.surface.ignoresSafeArea())
        .task {
            await load(path: initialPath)
        }
    }

    private func load(path: String) async {
        isLoading = true
        errorMessage = nil
        do {
            listing = try await store.listDirectory(path: path)
        } catch {
            errorMessage = error.localizedDescription
        }
        isLoading = false
    }
}
