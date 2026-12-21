// New site and Follow: the two small forms that come up as sheets.
import SwiftUI

struct NewSiteSheet: View {
    private enum Mode: String, CaseIterable {
        case fresh = "Start fresh"
        case curate = "Curate"
        case adopt = "Adopt an existing site"
    }

    @EnvironmentObject var model: AppModel
    @State private var mode: Mode = .fresh
    @State private var name = ""
    @State private var about = ""
    @State private var logo: URL?
    @State private var address = ""
    @State private var keyFile: URL?
    @State private var templateChange: APIError?
    @State private var sources = ""
    @State private var busy = false
    @State private var error: String?
    @FocusState private var nameFocused: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            Text("New site").font(Theme.heading(28))
            ScrollView {
                VStack(alignment: .leading, spacing: 20) {
                    Picker("Site type", selection: $mode) {
                        ForEach(Mode.allCases, id: \.self) { option in
                            Text(option.rawValue).tag(option)
                        }
                    }
                    .pickerStyle(.radioGroup).horizontalRadioGroupLayout()
                    .controlSize(.small).labelsHidden().font(Theme.formText)
                    .fixedSize(horizontal: true, vertical: true)
                    if mode == .adopt {
                        Text("Adopt restores published content. Keep a separate copy of any custom template. Restore it and check Preview before publishing, or features like sign-in and comments may disappear.")
                            .font(Theme.formText).fixedSize(horizontal: false, vertical: true)
                        Labeled(title: "IPNS name or ENS domain") {
                            TextField("k51… or yoursite.eth", text: $address).field(compact: true)
                        }
                        Labeled(title: "Site key (PEM)") {
                            HStack {
                                Button("Choose file…") {
                                    let panel = NSOpenPanel()
                                    if panel.runModal() == .OK { keyFile = panel.url; error = nil }
                                }.buttonStyle(BorderedButton(kind: .quiet))
                                Text(keyFile?.lastPathComponent ?? "No file chosen").lineLimit(1)
                            }
                        }
                    } else {
                        Labeled(title: "Name") {
                            TextField("Name", text: $name).field(compact: true).focused($nameFocused)
                        }
                        Labeled(title: "About") {
                            TextField("A line about it (optional)", text: $about).field(compact: true)
                        }
                        Labeled(title: "Logo") { SiteLogoPicker(selection: $logo) }
                    }
                    if mode == .curate {
                        Labeled(title: "Sites", help: "Combine posts from these sites, with credit to the original authors. Enter one ENS name or IPNS address per line.") {
                            TextEditor(text: $sources)
                                .font(Theme.formText)
                                .scrollContentBackground(.hidden)
                                .frame(height: 88)
                                .padding(6)
                                .fieldOutline()
                                .accessibilityLabel("Sites")
                        }
                    }
                }
                .padding(1)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .frame(maxHeight: mode == .curate ? 500 : 320)
            if let error {
                Text(error).font(Theme.formHelp).foregroundColor(Theme.attention)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: 8) {
                Spacer()
                Button("Cancel") { model.sheet = nil }
                    .buttonStyle(BorderedButton(kind: .quiet))
                    .keyboardShortcut(.cancelAction)
                Button(submitTitle) { create() }
                    .buttonStyle(BorderedButton(kind: .hot))
                    .disabled(!canCreate)
                    .keyboardShortcut(.defaultAction)
            }
        }
        .disabled(busy)
        .padding(Theme.content)
        .frame(width: 520)
        .background(Theme.paper)
        .interactiveDismissDisabled(busy)
        .defaultFocus($nameFocused, true)
        .task { nameFocused = true }
        .onChange(of: mode) { _ in error = nil }
        .alert("Adopt with the built-in template?", isPresented: Binding(
            get: { templateChange != nil }, set: { if !$0 { templateChange = nil } }
        ), presenting: templateChange) { change in
            Button("Cancel", role: .cancel) {}
            Button("Use built-in template", role: .destructive) {
                create(acceptTemplateChange: change.templateChangeCID)
            }
        } message: { change in
            Text(change.message)
        }
    }

    private var submitTitle: String {
        if mode == .adopt { return busy ? "Adopting…" : "Adopt site" }
        return busy ? "Creating…" : "Create"
    }

    private var canCreate: Bool {
        guard !busy else { return false }
        if mode == .adopt { return keyFile != nil && !address.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
        return !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            && (mode == .fresh || !sources.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
    }

    private func create(acceptTemplateChange: String? = nil) {
        guard canCreate else { return }
        error = nil
        busy = true
        Task { [mode, address, keyFile, name, about, logo, sources] in
            defer { busy = false }
            do {
                let id: String
                if mode == .adopt {
                    guard let keyFile else { return }
                    id = try await API.shared.adoptSite(address: address, keyFile: keyFile, acceptTemplateChange: acceptTemplateChange)
                } else {
                    id = try await API.shared.createSite(name: name, about: about, avatar: logo, sources: mode == .curate ? sources : nil).id
                }
                await model.load()
                model.sheet = nil
                model.screen = .site(id)
            } catch let change as APIError where mode == .adopt && change.templateChangeCID != nil {
                templateChange = change
            } catch { self.error = error.localizedDescription }
        }
    }
}

struct FollowSheet: View {
    init(address: String) { _name = State(initialValue: address) }

    @EnvironmentObject var model: AppModel
    @State private var name = ""
    @State private var busy = false

    var body: some View {
        VStack(alignment: .leading, spacing: 24) {
            Text("Follow a site").font(Theme.heading(28))
            Text("Croptop checks for new posts and helps host this site by keeping a copy on your Mac.").fixedSize(horizontal: false, vertical: true)
            Labeled(title: "Site address") { TextField("crop.top/peel, theirsite.eth or k51…", text: $name).field() }
            HStack(spacing: 8) {
                Spacer()
                Button("Cancel") { model.sheet = nil }.buttonStyle(BorderedButton(kind: .quiet)).keyboardShortcut(.cancelAction)
                Button(busy ? "Following…" : "Follow") {
                    busy = true
                    Task {
                        do {
                            try await API.shared.follow(name.trimmingCharacters(in: .whitespaces))
                            await model.load()
                            model.sheet = nil
                            model.screen = .feed
                            await model.refreshFeed()
                        } catch { model.show(error) }
                        busy = false
                    }
                }.buttonStyle(BorderedButton(kind: .hot)).disabled(name.trimmingCharacters(in: .whitespaces).isEmpty || busy).keyboardShortcut(.defaultAction)
            }
        }
        .padding(Theme.content)
        .frame(width: 520)
        .background(Theme.paper)
    }
}
