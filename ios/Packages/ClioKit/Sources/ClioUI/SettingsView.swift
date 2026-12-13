import ClioCore
import ClioNet
import SwiftUI

enum SettingsRoute: Hashable {
    case memory
    case models
}

/// Settings: connection, current node and epoch, models, memories, re-pair.
struct SettingsView: View {
    let model: AppModel
    var onDone: () -> Void
    @State private var confirmUnpair = false
    @State private var path: [SettingsRoute]

    init(model: AppModel, initialRoute: SettingsRoute? = nil, onDone: @escaping () -> Void) {
        self.model = model
        self.onDone = onDone
        _path = State(initialValue: initialRoute.map { [$0] } ?? [])
    }

    var body: some View {
        NavigationStack(path: $path) {
            List {
                Section {
                    row("连接", model.connectionSummary)
                    if case .offline(let reason) = model.state.connection {
                        Text(reason).font(.system(size: 14)).foregroundStyle(Color.clioSecondary)
                    }
                    if case .paired(let record) = model.phase {
                        row("大脑", record.brain.description, mono: true)
                    }
                } header: { header("连接") }

                Section {
                    row("节点", model.state.welcome?.nodeId ?? model.state.markers.nodeId ?? "—", mono: true)
                    row("角色", roleText)
                    row("纪元", model.state.welcome.map { "\($0.epoch)" } ?? "—", mono: true)
                    row("见过的最大纪元", "\(model.state.markers.maxEpoch)", mono: true)
                    row("已收到的序号", model.state.markers.lastSeq.map(String.init) ?? "—", mono: true)
                } header: { header("当前节点") } footer: {
                    Text("谁的纪元大谁是主节点。连到纪元更小的节点时只能看，不能写。")
                        .font(.system(size: 13)).foregroundStyle(Color.clioMuted)
                }

                Section {
                    NavigationLink(value: SettingsRoute.models) {
                        HStack {
                            Text("模型").foregroundStyle(Color.clioUI)
                            Spacer()
                            Text(model.modelSummary)
                                .font(.system(size: 14))
                                .foregroundStyle(model.modelNeedsAttention ? Color.clioAccentText : Color.clioSecondary)
                                .lineLimit(1)
                        }
                    }
                    .listRowBackground(Color.clioElevated)
                    NavigationLink(value: SettingsRoute.memory) {
                        HStack {
                            Text("记忆").foregroundStyle(Color.clioUI)
                            Spacer()
                            let proposed = model.state.memories.values.filter(\.isProposed).count
                            if proposed > 0 {
                                Text("\(proposed) 条待确认").font(.system(size: 14)).foregroundStyle(Color.clioAccentText)
                            }
                        }
                    }
                    .listRowBackground(Color.clioElevated)
                } header: { header("助手") }

                Section {
                    Button("重新配对") { confirmUnpair = true }
                        .foregroundStyle(Color.clioUI)
                } header: { header("配对") }

                Section {
                    row("版本", Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "—")
                } header: { header("关于") }
            }
            .scrollContentBackground(.hidden)
            .background(Color.clioCanvas)
            .navigationTitle("设置")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: SettingsRoute.self) { route in
                switch route {
                case .memory: MemoryView(model: model)
                case .models: ModelSettingsView(model: model)
                }
            }
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("完成", action: onDone)
                }
            }
            .confirmationDialog("重新配对", isPresented: $confirmUnpair, titleVisibility: .visible) {
                Button("忘掉这次配对，重新扫码") {
                    Task {
                        await model.runtime.unpair()
                        onDone()
                    }
                }
                Button("取消", role: .cancel) {}
            } message: {
                Text("会删掉这台手机的设备令牌、私网身份和本地缓存。数据都在大脑上，不会丢。")
            }
        }
        .tint(Color.clioProse)
    }

    private var roleText: String {
        switch model.state.access {
        case .writable?: "主节点"
        case .readOnlyNotPrimary(let role)?: role == .standby ? "备用节点（只读）" : "\(role.rawValue)（只读）"
        case .stale?: "已过期（只读）"
        case nil: "—"
        }
    }

    private func header(_ text: String) -> some View {
        Text(text).font(.system(size: 13)).foregroundStyle(Color.clioMuted)
    }

    private func row(_ title: String, _ value: String, mono: Bool = false) -> some View {
        HStack {
            Text(title).font(.system(size: 16)).foregroundStyle(Color.clioUI)
            Spacer()
            Text(value)
                .font(mono ? .system(size: 14, design: .monospaced) : .system(size: 14))
                .foregroundStyle(Color.clioSecondary)
                .lineLimit(1)
                .truncationMode(.middle)
                .textSelection(.enabled)
        }
        .listRowBackground(Color.clioElevated)
    }
}

/// Memories: confirm candidates, edit, delete. Writes need the primary.
struct MemoryView: View {
    let model: AppModel
    @State private var editing: Memory?
    @State private var draft = ""

    var body: some View {
        let memories = model.state.sortedMemories
        let proposed = memories.filter(\.isProposed)
        let kept = memories.filter { !$0.isProposed }
        List {
            if !model.state.canWrite {
                Text(model.connectionNotice ?? "现在只能看，不能改")
                    .font(.system(size: 14)).foregroundStyle(Color.clioSecondary)
                    .listRowBackground(Color.clioSunk)
            }
            if !proposed.isEmpty {
                Section {
                    ForEach(proposed) { m in
                        VStack(alignment: .leading, spacing: 10) {
                            Text(m.text).font(.system(size: 16)).foregroundStyle(Color.clioUI)
                            HStack(spacing: 10) {
                                Button("记住") { act { try model.client?.confirmMemory(m.id) } }
                                    .buttonStyle(.borderedProminent)
                                    .tint(Color.clioPrimaryBG)
                                    .foregroundStyle(Color.clioPrimaryFG)
                                Button("改一下") { startEdit(m) }.buttonStyle(.bordered)
                                Button("不要") { act { try model.client?.deleteMemory(m.id) } }.buttonStyle(.bordered)
                            }
                            .font(.system(size: 14, weight: .medium))
                            .disabled(!model.state.canWrite)
                        }
                        .padding(.vertical, 4)
                        .listRowBackground(Color.clioElevated)
                    }
                } header: { Text("待确认").font(.system(size: 13)).foregroundStyle(Color.clioMuted) }
            }
            Section {
                if kept.isEmpty {
                    Text("还没有记住的事").font(.system(size: 14)).foregroundStyle(Color.clioMuted)
                        .listRowBackground(Color.clioElevated)
                }
                ForEach(kept) { m in
                    Text(m.text).font(.system(size: 16)).foregroundStyle(Color.clioUI)
                        .listRowBackground(Color.clioElevated)
                        .swipeActions {
                            Button("删除") { act { try model.client?.deleteMemory(m.id) } }
                            Button("修改") { startEdit(m) }
                        }
                        .contextMenu {
                            Button("修改") { startEdit(m) }
                            Button("删除") { act { try model.client?.deleteMemory(m.id) } }
                        }
                }
            } header: { Text("已记住").font(.system(size: 13)).foregroundStyle(Color.clioMuted) }
        }
        .scrollContentBackground(.hidden)
        .background(Color.clioCanvas)
        .navigationTitle("记忆")
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { model.client?.refreshMemories() }
        .onAppear { model.client?.refreshMemories() }
        .sheet(item: $editing) { m in
            NavigationStack {
                TextEditor(text: $draft)
                    .font(.system(size: 16))
                    .padding()
                    .navigationTitle("修改记忆")
                    .navigationBarTitleDisplayMode(.inline)
                    .toolbar {
                        ToolbarItem(placement: .cancellationAction) { Button("取消") { editing = nil } }
                        ToolbarItem(placement: .confirmationAction) {
                            Button("保存") {
                                let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
                                act { try model.client?.updateMemory(m.id, text: text) }
                                editing = nil
                            }
                            .disabled(draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !model.state.canWrite)
                        }
                    }
            }
            .presentationDetents([.medium])
        }
    }

    private func startEdit(_ m: Memory) {
        draft = m.text
        editing = m
    }

    private func act(_ body: () throws -> Void) {
        do { try body() } catch {}
    }
}
