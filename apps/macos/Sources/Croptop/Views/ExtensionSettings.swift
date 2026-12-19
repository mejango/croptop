import SwiftUI
import UniformTypeIdentifiers

struct SiteExtension: Codable, Hashable, Identifiable {
    struct Field: Codable, Hashable {
        let key, label: String
        var value: String
    }

    let id, name, version, slot: String
    let height: Int
    let html: String
    let origins: [String]
    var fields: [Field]
    var storage: String?
    var bridgeReviewType: String?
    var bridgeResultType: String?
    var signInOrigin: String?
    var signInPath: String?
    var signInEnabled: Bool? {
        didSet { if signInEnabled != true { identityEnabled = nil } }
    }
    var identityEnabled: Bool? {
        didSet { if identityEnabled != true { shareIdentity = nil } }
    }
    var shareIdentity: Bool?

    private var validSignInPath: Bool {
        guard let path = signInPath else { return true }
        return signInOrigin != nil && path.utf8.count <= 256 &&
            path.range(of: #"^/[A-Za-z0-9._~/-]*\z"#, options: .regularExpression) != nil &&
            !path.contains("//") && !path.split(separator: "/").contains { $0 == "." || $0 == ".." }
    }

    static let maxFileBytes = 128 * 1024

    var exportFilename: String {
        let safe = id.range(of: #"^[A-Za-z][A-Za-z0-9._-]{0,63}\z"#, options: .regularExpression) != nil
        return (safe ? id : "extension") + ".croptop.json"
    }

    func exportData() throws -> Data {
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys, .withoutEscapingSlashes]
        var portable = self
        portable.signInEnabled = nil
        let data = try encoder.encode(portable)
        guard data.count <= Self.maxFileBytes else {
            throw APIError(message: "Shorten the settings to keep the extension under 128 KB.")
        }
        return data
    }

    static func importing(_ data: Data, into packages: [Self]) throws -> Self {
        guard let item = try? JSONDecoder().decode(Self.self, from: data),
              let source = try JSONSerialization.jsonObject(with: data) as? NSDictionary,
              source.isEqual(try JSONSerialization.jsonObject(with: JSONEncoder().encode(item))),
              item.signInEnabled == nil, item.identityEnabled == nil, item.shareIdentity == nil, item.validSignInPath,
              [item.bridgeReviewType, item.bridgeResultType].compactMap({ $0 }).allSatisfy({
                  $0.utf8.count <= 128 && $0.range(of: #"^[a-z0-9][a-z0-9._-]*:[a-z0-9][a-z0-9._-]*\z"#, options: .regularExpression) != nil
              }),
              item.signInOrigin.map({ $0.hasPrefix("https://") && item.origins.contains($0) }) ?? true,
              item.storage.map({ ["memory", "local"].contains($0) }) ?? true,
              Set(item.fields.map(\.key)).count == item.fields.count else {
            throw APIError(message: "Choose a valid Croptop extension JSON file.")
        }
        guard !packages.contains(where: { $0.id == item.id }) else {
            throw APIError(message: "This extension is already installed.")
        }
        return item
    }
}

extension Site {
    func extensionChange(_ packages: [SiteExtension]) throws -> Any? {
        guard packages != (croptopExtensions ?? []) else { return nil }
        return try JSONSerialization.jsonObject(with: JSONEncoder().encode(packages))
    }
}

// SwiftUI can read or commit a focused control after its row disappeared.
// Resolve by identity on every access and ignore writes to a removed row.
extension Binding {
    func extensionRow<Row, Key: Equatable>(_ row: Row, by key: KeyPath<Row, Key>) -> Binding<Row> where Value == [Row] {
        Binding<Row>(
            get: { wrappedValue.first { $0[keyPath: key] == row[keyPath: key] } ?? row },
            set: { updated in
                guard let index = wrappedValue.firstIndex(where: { $0[keyPath: key] == row[keyPath: key] }) else { return }
                wrappedValue[index] = updated
            }
        )
    }
}

struct ExtensionSettings: View {
    @Binding var packages: [SiteExtension]
    @State private var error: String?

    var body: some View {
        DisclosureGroup("Website extensions") {
            VStack(alignment: .leading, spacing: 12) {
                Text("Install only extensions you trust. Their code and settings are public when you publish. Never enter secrets.")
                    .font(Theme.formHelp).foregroundColor(Theme.muted)
                ForEach(packages) { item in
                    let binding = $packages.extensionRow(item, by: \.id)
                    Divider()
                    HStack {
                        Text(item.name + " " + item.version).font(Theme.formLabel)
                        Spacer()
                        Button("Export…") { export(item) }.buttonStyle(BorderedButton())
                    }
                    Text(item.slot.replacingOccurrences(of: "-", with: " ").capitalized).font(Theme.formHelp)
                    Text(item.origins.isEmpty ? "No external connections requested" : "External connections\n" + item.origins.joined(separator: "\n"))
                        .font(Theme.formHelp).textSelection(.enabled)
                    if let provider = item.signInOrigin {
                        Toggle("Allow sign-in on this site via " + provider + (item.signInPath ?? "/croptop/sign-in"), isOn: Binding(
                            get: { binding.wrappedValue.signInEnabled == true },
                            set: { binding.wrappedValue.signInEnabled = $0 ? true : nil }
                        ))
                        Text("Visitors choose whether to open the provider in a new tab. Publish to apply changes.")
                            .font(Theme.formHelp).foregroundColor(Theme.muted)
                        if item.signInEnabled == true {
                            Toggle("Allow the provider dialog for identity and approvals", isOn: Binding(
                                get: { binding.wrappedValue.identityEnabled == true },
                                set: { binding.wrappedValue.identityEnabled = $0 ? true : nil }
                            ))
                            Text("Croptop remembers the public account across posts until reload. Visitors review each action with the provider.")
                                .font(Theme.formHelp).foregroundColor(Theme.muted)
                            if item.identityEnabled == true {
                                Toggle("Share the public account", isOn: Binding(
                                    get: { binding.wrappedValue.shareIdentity == true },
                                    set: { binding.wrappedValue.shareIdentity = $0 ? true : nil }
                                ))
                                Text("Only the public account is shared with other extensions on this site that have sharing enabled and use the same provider URL and message types.")
                                    .font(Theme.formHelp).foregroundColor(Theme.muted)
                            }
                        }
                    }
                    if let storage = item.storage {
                        Text(storage == "local" ? "Saves data in visitors’ browsers across visits. Site scripts can read it." : "Remembers data until the page reloads.")
                            .font(Theme.formHelp)
                    }
                    ForEach(item.fields, id: \.key) { field in
                        Labeled(title: field.label) {
                            TextField(field.label, text: binding.fields.extensionRow(field, by: \.key).value, axis: .vertical).field(compact: true)
                        }
                    }
                    HStack {
                        Button("Move up") { move(item.id, by: -1) }.disabled(packages.first?.id == item.id)
                        Button("Move down") { move(item.id, by: 1) }.disabled(packages.last?.id == item.id)
                        Button("Remove") { [id = item.id] in packages.removeAll { $0.id == id } }
                    }.buttonStyle(BorderedButton())
                }
                if let error { Text(error).font(Theme.formHelp) }
                Button("Add extension…", action: choose).buttonStyle(BorderedButton())
            }.padding(.top, 12)
        }.font(Theme.formText)
    }

    private func move(_ id: String, by offset: Int) {
        guard let i = packages.firstIndex(where: { $0.id == id }), packages.indices.contains(i + offset) else { return }
        packages.swapAt(i, i + offset)
    }

    private func export(_ item: SiteExtension) {
        let panel = NSSavePanel()
        panel.allowedContentTypes = [.json]
        panel.nameFieldStringValue = item.exportFilename
        panel.message = "This file includes the extension code and current settings."
        guard panel.runModal() == .OK, let url = panel.url else { return }
        do {
            try item.exportData().write(to: url, options: .atomic)
            error = nil
        } catch { self.error = error.localizedDescription }
    }

    private func choose() {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [.json]
        guard panel.runModal() == .OK, let url = panel.url else { return }
        do {
            let file = try FileHandle(forReadingFrom: url)
            defer { try? file.close() }
            let maxBytes = SiteExtension.maxFileBytes
            let data = try file.read(upToCount: maxBytes + 1) ?? Data()
            guard data.count <= maxBytes else { throw APIError(message: "Choose a file up to 128 KB.") }
            let item = try SiteExtension.importing(data, into: packages)
            packages.append(item)
            error = nil
        } catch { self.error = error.localizedDescription }
    }
}
