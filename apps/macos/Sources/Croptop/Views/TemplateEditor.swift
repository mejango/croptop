import SwiftUI

struct InstalledTemplate: Decodable {
    let cid, name, version: String
    var label: String { "\(name) \(version) " + (cid.isEmpty ? "(built in)" : "(\(cid.prefix(12))…)") }
}

struct SiteTemplate: Decodable {
    struct Choice: Decodable { let cid: String?; let forked: Bool }
    let choice: Choice
    let source: String
    let editable: [String]
    var active: String { choice.cid ?? "" }
    var canEdit: Bool { choice.forked && source == "fork" }
    func initialFile(_ previous: String) -> String? {
        [previous, "assets/style.css"].first(where: editable.contains) ?? editable.first
    }
}

struct TemplateUpdates: Decodable {
    let changed, edited: [String]?
}

struct TemplateEditor: View {
    let siteID, siteName: String
    @Environment(\.dismiss) private var dismiss
    @State private var installed: [InstalledTemplate] = []
    @State private var info: SiteTemplate?
    @State private var selected = ""
    @State private var address = ""
    @State private var file = ""
    @State private var saved = ""
    @State private var text = ""
    @State private var busy = false
    @State private var failure: String?
    @State private var notice: String?
    @State private var reset = false
    @State private var updates: TemplateUpdates?
    @State private var replaceFile: String?
    private let api = API.shared
    private var installAddress: String { address.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var dirty: Bool { !text.utf8.elementsEqual(saved.utf8) }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Text("Template").font(Theme.heading(26))
                Text(siteName).lineLimit(1).foregroundColor(Theme.muted)
                Spacer()
                if busy { ProgressView().controlSize(.small) }
                Link("Preview", destination: api.siteFile(siteID, "")).disabled(busy || dirty)
                Button("Done") { dismiss() }.keyboardShortcut(.cancelAction).disabled(busy || dirty)
            }
            Text("Template changes save separately from site settings. Preview before publishing.")
                .font(Theme.body(13)).foregroundColor(Theme.muted)
            if let failure { Text(failure).foregroundColor(.red).lineLimit(3).textSelection(.enabled) }
            if let notice { Text(notice).foregroundColor(Theme.muted) }
            Group {
                if let info {
                    controls(info).disabled(dirty)
                    if !info.editable.isEmpty {
                        HStack {
                            Picker("Active file", selection: Binding(get: { file }, set: { path in
                                run { try await open(path) }
                            })) {
                                if file.isEmpty { Text("Choose file").tag("") }
                                ForEach(info.editable, id: \.self) { Text($0).tag($0) }
                            }.disabled(dirty)
                            if info.canEdit && dirty {
                                Button("Discard edits") { text = saved }
                                Button("Save") {
                                    run {
                                        try await api.saveTemplateFile(siteID, file: file, text: text)
                                        saved = text
                                        updates = nil
                                        notice = "File saved. Open Preview to check your changes."
                                    }
                                }.buttonStyle(BorderedButton(kind: .hot)).keyboardShortcut("s")
                            }
                        }
                        TextEditor(text: $text).font(Theme.code).disableAutocorrection(true)
                            .disabled(!info.canEdit || file.isEmpty).padding(6).fieldOutline()
                    } else { Spacer() }
                } else {
                    if !busy { Button("Retry") { run { try await reload() } } }
                    Spacer()
                }
            }.disabled(busy)
        }
        .buttonStyle(BorderedButton()).font(Theme.formText).padding(24)
        .frame(width: 780, height: 580).background(Theme.paper)
        .interactiveDismissDisabled(dirty || busy)
        .onAppear { run { try await reload() } }
        .alert("Discard this site’s fork?", isPresented: $reset) {
            Button("Reset to original", role: .destructive) {
                run { try await api.setTemplateFork(siteID, enabled: false); try await reload() }
            }
            Button("Cancel", role: .cancel) {}
        } message: { Text("All local template edits will be deleted. This cannot be undone.") }
        .alert("Replace this file?", isPresented: Binding(get: { replaceFile != nil }, set: { if !$0 { replaceFile = nil } }), presenting: replaceFile) { path in
            Button("Replace", role: .destructive) {
                run { try await api.takeTemplateUpdate(siteID, file: path); try await reload() }
            }
            Button("Cancel", role: .cancel) {}
        } message: { path in Text("The upstream copy will replace \(path), including any local edits.") }
    }

    @ViewBuilder private func controls(_ info: SiteTemplate) -> some View {
        if info.choice.forked {
            HStack {
                Text(info.canEdit ? "Editing this site’s fork" : "Fork missing. Restore its folder or reset before publishing.")
                Spacer()
                if info.canEdit {
                    Button("Check for updates") {
                        run {
                            let result = try await api.templateUpdates(siteID)
                            updates = result
                            if result.changed?.isEmpty != false { notice = "No template updates found." }
                        }
                    }
                }
                Button("Reset to original…") { reset = true }
            }
            if let updates, let paths = updates.changed, !paths.isEmpty {
                ScrollView {
                    ForEach(paths, id: \.self) { path in
                        HStack {
                            Text(path).lineLimit(1)
                            if updates.edited?.contains(path) == true { Text("Locally edited").foregroundColor(Theme.hot) }
                            Spacer()
                            Button("Take update…") { replaceFile = path }
                        }
                    }
                }.frame(maxHeight: 90)
            }
        } else {
            HStack {
                Picker("Template", selection: $selected) {
                    ForEach(installed, id: \.cid) { item in Text(item.label).tag(item.cid) }
                }
                Button("Apply") {
                    run { try await api.selectTemplate(siteID, cid: selected); try await reload() }
                }.disabled(selected == info.active).opacity(selected == info.active ? 0.45 : 1)
                Button("Fork to edit") {
                    run { try await api.setTemplateFork(siteID, enabled: true); try await reload() }
                }.disabled(selected != info.active).opacity(selected != info.active ? 0.45 : 1)
            }
            HStack {
                TextField("Template CID or ENS name", text: $address).field(compact: true)
                Button("Install") {
                    let name = installAddress
                    run {
                        let item = try await api.installTemplate(name)
                        installed = try await api.installedTemplates()
                        address = ""
                        selected = item.cid
                        notice = "Installed \(item.name). Choose Apply to use it on this site."
                    }
                }.disabled(installAddress.isEmpty).opacity(installAddress.isEmpty ? 0.45 : 1)
            }
            Text("Templates can run code on your site. Only apply ones you trust.")
                .font(Theme.body(13)).foregroundColor(Theme.muted)
        }
    }

    private func run(_ action: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        failure = nil
        notice = nil
        Task { @MainActor in
            defer { busy = false }
            do { try await action() } catch { failure = error.localizedDescription }
        }
    }

    private func reload() async throws {
        info = nil
        updates = nil
        let current = try await api.siteTemplate(siteID)
        installed = try await api.installedTemplates()
        selected = current.active
        let path = current.initialFile(file)
        file = ""
        saved = ""
        text = ""
        info = current
        if let path { try await open(path) }
    }

    private func open(_ path: String) async throws {
        let content = try await api.templateFile(siteID, file: path)
        file = path
        saved = content
        text = content
    }
}
