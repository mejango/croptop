import SwiftUI
import AppKit
import UniformTypeIdentifiers

/// Mobile owns its saved-site baseline from entry (including its initial read)
/// until navigation away. Other mutations cannot race that read or its handoff.
struct SiteSettingsOperationState {
    let busy: Bool
    let publishing: Bool
    let phonePreparationCleanups: Int
    let mobileSelected: Bool

    var canEnterMobile: Bool { !busy && !publishing }
    var blocksMutation: Bool { !canEnterMobile || phonePreparationCleanups > 0 || mobileSelected }
}

struct SiteLogoPicker: View {
    @Binding var selection: URL?
    var current: URL?
    @State private var error: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 16) {
                Group {
                    if let url = selection ?? current { AttachmentImage(url: url) }
                    else { Text("✂️").font(.system(size: 30)) }
                }
                .frame(width: 88, height: 88)
                .overlay(Rectangle().stroke(Theme.rule, lineWidth: Theme.border))
                VStack(alignment: .leading, spacing: 8) {
                    Button("Choose image…", action: choose).buttonStyle(BorderedButton())
                    if selection != nil {
                        Button("Remove selection") { selection = nil; error = nil }.buttonStyle(.hover).font(Theme.body(13))
                    }
                    Text("PNG, JPEG or GIF. Optional.").font(Theme.body(13)).foregroundColor(Theme.muted)
                }
            }
            if let error { Text(error).font(Theme.body(13)).foregroundColor(Theme.ink) }
        }
    }
    private func choose() {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [.png, .jpeg, .gif]
        panel.allowsMultipleSelection = false
        panel.canChooseDirectories = false
        if panel.runModal() == .OK, let url = panel.url {
            guard let size = try? url.resourceValues(forKeys: [.fileSizeKey]).fileSize, size <= 5 * 1024 * 1024, NSImage(contentsOf: url) != nil else {
                error = "Choose an image smaller than 5 MB."; return
            }
            selection = url; error = nil
        }
    }
}

struct SiteSettingsView: View {
    @EnvironmentObject var model: AppModel
    var siteID: String
    @State private var section = "Site"
    @State private var original: Site?
    @State private var name = ""
    @State private var about = ""
    @State private var domain = ""
    @State private var customDomain = ""
    @State private var gateway = "crop.top"
    @State private var storage = SiteStorage.p2p
    @State private var storageChoiceChanged = false
    @State private var freeName = ""
    @State private var showTemplate = false
    @State private var extensions: [SiteExtension] = []
    @State private var headCode = ""
    @State private var bodyCode = ""
    @State private var privateSearch = false
    @State private var analyticsDomain = ""
    @State private var analyticsServer = "plausible.io"
    @State private var avatar: URL?
    @State private var values: [String: Any] = [:]
    @State private var originalValues: [String: Any] = [:]
    @State private var schema: [String: TemplateSetting] = [:]
    @State private var gateways: [GatewayChoice] = []
    @State private var shopTestnets = false
    @State private var openingShop = false
    @State private var connectionTestnets = false
    @State private var savingSettings = false
    @State private var managingSite = false
    @State private var claiming = false
    @State private var claimNotice: String?
    @State private var claimError: String?
    @State private var ensNotice: String?
    @State private var error: String?
    @State private var notice: String?
    @State private var phoneRefreshFailed = false
    @State private var confirmDelete = false
    @State private var moveTarget = ""
    @State private var confirmMove = false

    init(siteID: String, section: String = "Site") {
        self.siteID = siteID
        _section = State(initialValue: Self.sections.contains(section) ? section : "Site")
    }

    // Keep the shop editor available for a future return of Money settings.
    private static let showMoney = false
    static let sections = ["Site", "Access", "Mobile", "Money", "Contributors", "Advanced"]
        .filter { showMoney || $0 != "Money" }
    private var knownENS: String? { model.following.first { $0.ipns == original?.ipns && $0.name.hasSuffix(".eth") }?.name }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            ViewThatFits(in: .horizontal) {
                HStack(alignment: .top, spacing: 16) {
                    settingsTitle.fixedSize(horizontal: true, vertical: false)
                    Spacer(minLength: 16)
                    if original != nil { settingsActions }
                }
                VStack(alignment: .leading, spacing: 12) {
                    if original != nil { settingsActions.frame(maxWidth: .infinity, alignment: .trailing) }
                    settingsTitle
                }
            }.padding(.bottom, 12)
            ScrollView(.horizontal, showsIndicators: false) { HStack(spacing: 24) {
                ForEach(Self.sections, id: \.self) { item in
                    Button { if section != item { notice = nil }; section = item } label: {
                        Text(item).font(Theme.tab).foregroundColor(section == item ? Theme.ink : Theme.muted)
                            .padding(.vertical, 10)
                            .overlay(alignment: .bottom) { Rectangle().fill(section == item ? Theme.rule : .clear).frame(height: 1) }
                    }.buttonStyle(.hover).accessibilityAddTraits(section == item ? .isSelected : [])
                        .disabled(item == "Mobile" && !operationState.canEnterMobile)
                }
                Spacer(minLength: 0)
            }
            }
            if let error {
                HStack {
                    Text(error).font(Theme.body(14))
                    if original == nil { Button("Retry") { Task { await load() } }.buttonStyle(BorderedButton()) }
                    else if phoneRefreshFailed {
                        Button("Retry") { Task { await refreshSavedPhoneSite() } }.buttonStyle(BorderedButton())
                    }
                }
                    .padding(12).overlay(Rectangle().stroke(Theme.ink, lineWidth: Theme.border))
            }
            if let notice { Text(notice).font(Theme.body(14)) }
            if original == nil {
                if error == nil { LoadingTicker(accessibilityLabel: "Loading settings") }
                Spacer()
            } else {
                ScrollView {
                    VStack(alignment: .leading, spacing: 24) {
                        switch section {
                        case "Access": accessFields
                        case "Mobile": MobileSettingsView(siteID: siteID, onSavedSite: mergeSavedPhoneSite,
                                                          onDone: { section = "Site" }, onCleanup: refreshSavedPhoneSite)
                            .disabled(!operationState.canEnterMobile)
                        case "Money": paymentFields
                        case "Advanced": advancedFields
                        case "Contributors": ContributorsView(siteID: siteID)
                        default: siteFields
                        }
                    }.font(Theme.formText).frame(maxWidth: 720, alignment: .leading).padding(2)
                }

            }
        }
        .padding(Theme.content)
        .disclosureGroupStyle(FullRowDisclosureStyle())
        .task(id: siteID) {
            await load()
            guard Self.showMoney else { return }
            while !Task.isCancelled {
                do { try await Task.sleep(nanoseconds: 5_000_000_000) } catch { break }
                await refreshShopSettings()
            }
        }
        .sheet(isPresented: $showTemplate) {
            TemplateEditor(siteID: siteID, siteName: original?.name ?? "")
        }
        .alert("Remove this site from this computer?", isPresented: $confirmDelete) {
            Button("Remove site", role: .destructive) { Task { await removeSite() } }
                .disabled(siteOperationInProgress)
            Button("Cancel", role: .cancel) {}
        } message: { Text("This removes its local posts and publishing key. Keep a backup first. Published copies may remain online.") }
    }

    private var settingsTitle: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Site settings").font(Theme.heading(28))
            if let original { Text(original.name).font(Theme.body(14)).foregroundColor(Theme.muted) }
        }
    }

    private var settingsHighlight: Color {
        guard let value = (values["highlightColor"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines),
              value.range(of: "^#?[A-Fa-f0-9]{6}$", options: .regularExpression) != nil,
              let hex = UInt32(value.replacingOccurrences(of: "#", with: ""), radix: 16) else { return Theme.hot }
        return Color(hex: hex)
    }

    private var busy: Bool { savingSettings || managingSite || claiming }

    private var settingsActions: some View {
        HStack(spacing: 16) {
            if section == "Contributors" {
                Button { model.publish(siteID) } label: {
                    Label("Publish", systemImage: "arrow.up.right")
                }.disabled(siteOperationInProgress)
                Button { model.screen = .site(siteID) } label: {
                    Label("Done", systemImage: "checkmark")
                }
            } else {
                HStack(spacing: 8) {
                    IconActionButton("Cancel", systemImage: "xmark") { model.screen = .site(siteID) }
                        .disabled(busy)
                    IconActionButton(savingSettings ? "Saving…" : "Save settings", systemImage: "checkmark") { save(publish: false) }
                        .disabled(saveDisabled).keyboardShortcut("s")
                }
                Button { save(publish: true) } label: {
                    Text(savingSettings ? "Saving…" : "Save & publish")
                }.buttonStyle(BorderedButton(kind: .hot))
                    .disabled(saveDisabled)
            }
        }.buttonStyle(TextActionButtonStyle()).fixedSize(horizontal: true, vertical: false)
    }

    private var saveDisabled: Bool {
        siteOperationInProgress || phoneRefreshFailed
            || name.trimmingCharacters(in: .whitespaces).isEmpty
    }

    private var siteOperationInProgress: Bool {
        operationState.blocksMutation
    }

    private var operationState: SiteSettingsOperationState {
        SiteSettingsOperationState(busy: busy, publishing: model.publishing.contains(siteID),
                                   phonePreparationCleanups: model.phonePreparationCleanups, mobileSelected: section == "Mobile")
    }

    private func mergeSavedPhoneSite(_ saved: Site) {
        guard let previous = original, saved.id == siteID else { return }
        let merged = MobileSettingsSavedSiteMerge(saved: saved, previous: previous, storage: storage,
                                                  storageChoiceChanged: storageChoiceChanged, gateway: gateway)
        storage = merged.storage
        storageChoiceChanged = merged.storageChoiceChanged
        gateway = merged.gateway
        if freeName == (previous.croptopName ?? "") {
            freeName = SiteStorage.isCroptopHost(saved.croptopHost) ? (saved.croptopName ?? "") : ""
        }
        original = saved
        if phoneRefreshFailed { error = nil; phoneRefreshFailed = false }
        // Every other field remains a local draft. Calling load() here would
        // silently discard edits made in Site/Access/Advanced before Mobile.
    }

    private func refreshSavedPhoneSite() async {
        do {
            let saved = try await API.shared.site(siteID)
            guard saved.id == siteID else { throw APIError(message: "The saved site changed.") }
            mergeSavedPhoneSite(saved)
        }
        catch {
            phoneRefreshFailed = true
            self.error = "Could not refresh the saved hosting settings. Your edits are kept. Retry before saving."
        }
        await model.load()
    }

    private var siteFields: some View {
        VStack(alignment: .leading, spacing: 24) {
            Labeled(title: "Site name") { TextField("Your site’s name", text: $name).field() }
            Labeled(title: "About", help: "A short introduction to your site.") {
                TextEditor(text: $about).font(Theme.formText).frame(height: 90).padding(8).fieldOutline()
            }
            Labeled(title: "Logo") { SiteLogoPicker(selection: $avatar, current: API.shared.siteFile(siteID, "avatar.png")) }
            appearanceFields
        }
    }

    // How visitors reach the site: where it is stored, then the names and
    // links that depend on that choice.
    private var accessFields: some View {
        VStack(alignment: .leading, spacing: 24) {
            VStack(alignment: .leading, spacing: 8) {
                Text("Site address").font(Theme.formLabel)
                Text("ipns://" + (original?.ipns ?? ""))
                    .font(Theme.formHelp).textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
            }
            storageFields
            if usesCroptop && original.map({ $0.storage.usesCroptop(original: $0) }) == true {
                Labeled(title: "Free site name") {
                    HStack(spacing: 8) {
                        TextField("yourname", text: $freeName).field().disabled(claiming)
                            .onChange(of: freeName) { _ in claimNotice = nil; claimError = nil }
                        Button(claiming ? "Claiming…" : "Claim") { Task { await claim() } }.buttonStyle(BorderedButton()).disabled(saveDisabled || freeName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }.frame(maxWidth: 440, alignment: .leading)
                    Text("crop.top/" + (freeName.isEmpty ? "yourname" : freeName)).font(Theme.body(14)).textSelection(.enabled)
                    if claiming {
                        LoadingTicker(accessibilityLabel: "Reserving your address")
                    }
                    if let claimNotice {
                        Label(claimNotice, systemImage: "checkmark.circle.fill").font(Theme.body(14)).foregroundColor(Theme.ink)
                    }
                    if let claimError {
                        Label("Couldn’t claim this address: " + claimError, systemImage: "exclamationmark.circle").font(Theme.body(14))
                    }
                }
            } else {
                Labeled(title: "Free site name") {
                    if usesCroptop {
                        Text("Save your storage choice to claim a name.")
                            .font(Theme.formHelp).foregroundColor(Theme.muted)
                    } else {
                        Text("Turn on Use crop.top above to claim a free site name.")
                            .font(Theme.formHelp).foregroundColor(Theme.muted)
                    }
                }
            }
            Labeled(title: "Website gateway", help: "Where links to your site point. crop.top is offered when Use crop.top is on.") {
                Picker("Website gateway", selection: Binding(get: {
                    storage.effectiveGateway(gateway)
                }, set: { gateway = $0 })) {
                    ForEach(gateways.filter { storage == .hosted || $0.Key != "crop.top" }) { item in
                        Text(item.Name).tag(item.Key)
                    }
                }.labelsHidden().fixedSize()
            }
            VStack(alignment: .leading, spacing: 8) {
                Labeled(title: "ENS name", help: "Use an ENS name you own, such as yoursite.eth. Saving the name here does not change its ENS records.") {
                    TextField("yoursite.eth", text: $domain).field().frame(maxWidth: 440, alignment: .leading)
                    if domain.isEmpty, let knownENS {
                        Button("Use " + knownENS) { domain = knownENS }.buttonStyle(BorderedButton())
                    }
                }
                DisclosureGroup("Connect your ENS name") {
                    VStack(alignment: .leading, spacing: 24) {
                        HStack(alignment: .top, spacing: 8) {
                            Text("1.").font(Theme.formLabel)
                                .frame(width: 16, alignment: .leading).accessibilityHidden(true)
                            VStack(alignment: .leading, spacing: 8) {
                                Button {
                                    let address = "ipns://" + (original?.ipns ?? "")
                                    copy(address)
                                    let ensName = domain.trimmingCharacters(in: .whitespacesAndNewlines)
                                    let url = URL(string: "https://app.ens.domains")!.appendingPathComponent(ensName)
                                    if NSWorkspace.shared.open(url) {
                                        ensNotice = "Site address copied. Finish connecting in the ENS app."
                                    } else { ensNotice = "Site address copied. Open app.ens.domains in your browser to continue." }
                                } label: {
                                    Text("Copy site address and open ENS").font(Theme.formLabel).underline()
                                }.buttonStyle(.hover)
                                    .accessibilityLabel("Step 1: Copy site address and open ENS")
                                    .disabled(domain.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || original?.ipns.isEmpty != false)
                                if domain.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                                    Text("Enter your ENS name above to continue.").font(Theme.formHelp).foregroundColor(Theme.muted)
                                }
                                if let ensNotice { Text(ensNotice).font(Theme.formText) }
                            }
                        }.fixedSize(horizontal: false, vertical: true)
                        SetupStep(number: 2, title: "Set your content hash") {
                            Text("Connect the wallet that manages your name. Choose Edit Profile → Other → Content Hash and paste the address.")
                        }
                        SetupStep(number: 3, title: "Save in your wallet") {
                            Text("Save and approve in your wallet. You only need to do this once; future publishes keep the same address.")
                        }
                    }
                    .font(Theme.formText)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.top, 8)
                }.font(Theme.formText)
            }
            CustomDomainSetup(domain: $customDomain, ipns: original?.ipns ?? "")
        }
    }

    private var storageFields: some View {
        VStack(alignment: .leading, spacing: 24) {
            if original?.croptopStorageNeedsReview == true {
                Text(StoragePublishReview.explanation).font(Theme.formHelp).foregroundColor(Theme.muted)
            }
            VStack(alignment: .leading, spacing: 8) {
                Text("Peer-to-peer storage").font(Theme.formLabel)
                Text("Your site is stored on this computer and shared with peers. How fast it loads online, and whether it loads at all, depends on how reliable those peers are. With no other reliable peer, visitors can reach it only while Croptop is open and this computer is online, and it may load slowly.")
                    .font(Theme.formHelp).foregroundColor(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
            SiteHostingToggle(isOn: Binding(get: { usesCroptop }, set: { enabled in
                guard let original else { return }
                let choice = SiteStorage.choosingCroptop(enabled, original: original)
                storage = choice.storage; storageChoiceChanged = choice.changed
            }), changed: storageChoiceChanged, busy: siteOperationInProgress,
                canSave: !saveDisabled, saving: savingSettings,
                save: { save(publish: true) })
            if let original, !SiteStorage.isCroptopHost(original.croptopHost) {
                Text("This site has a custom publishing host. Turn on crop.top and save to switch hosts. Any free site name must be claimed again on crop.top.")
                    .font(Theme.formHelp).foregroundColor(Theme.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    private var usesCroptop: Bool {
        original.map { storage.usesCroptop(original: $0, explicitlyChanged: storageChoiceChanged) } ?? false
    }

    private var appearanceFields: some View {
        VStack(alignment: .leading, spacing: 24) {
            if schema["backgroundColor"] != nil || schema["foregroundColor"] != nil {
                VStack(alignment: .leading, spacing: 16) {
                    colorField("backgroundColor", title: "Background color", help: "Leave background and foreground blank to use the template's light and dark themes. Your site opens in light, and visitors can switch to dark with the theme button.")
                    colorField("foregroundColor", title: "Foreground color")
                    if values["highlightColor"] != nil {
                        colorField("highlightColor", title: "Link color")
                    }
                    if automaticColors {
                        HStack(spacing: 12) {
                            colorPreview("Light", background: Color(hex: SiteColor.lightBackground), foreground: Color(hex: SiteColor.lightForeground))
                            colorPreview("Dark", background: Color(hex: SiteColor.darkBackground), foreground: Color(hex: SiteColor.darkForeground))
                        }.frame(maxWidth: 440, alignment: .leading)
                    } else {
                        colorPreview("Your site", background: websiteColor("backgroundColor"), foreground: websiteColor("foregroundColor"))
                            .frame(maxWidth: 440, alignment: .leading)
                    }
                }
            } else if values["highlightColor"] != nil {
                colorField("highlightColor", title: "Link color")
            }
        }
    }

    private var automaticColors: Bool {
        SiteColor.hex(values["backgroundColor"] as? String) == nil && SiteColor.hex(values["foregroundColor"] as? String) == nil
    }

    private func colorPreview(_ title: String, background: Color, foreground: Color) -> some View {
        HStack(spacing: 12) {
            Text(title).foregroundColor(foreground)
            Text("Link").foregroundColor(settingsHighlight)
        }
        .padding(16).frame(maxWidth: .infinity, alignment: .leading)
        .background(background)
        .overlay(Rectangle().stroke(foreground, lineWidth: 1))
        .accessibilityLabel(title + " color preview")
    }

    private func websiteColor(_ key: String) -> Color {
        if key == "highlightColor" { return settingsHighlight }
        if let hex = SiteColor.hex(values[key] as? String) { return Color(hex: hex) }
        let otherKey = key == "backgroundColor" ? "foregroundColor" : "backgroundColor"
        if let other = SiteColor.hex(values[otherKey] as? String) { return Color(hex: SiteColor.contrasting(other)) }
        return Color(hex: key == "backgroundColor" ? SiteColor.lightBackground : SiteColor.lightForeground)
    }

    private func colorField(_ key: String, title: String, help: String? = nil) -> some View {
        Labeled(title: title, help: help) {
            HStack(spacing: 12) {
                ColorPicker(title, selection: Binding(get: {
                    websiteColor(key)
                }, set: { color in
                    if let rgb = NSColor(color).usingColorSpace(.sRGB) {
                        values[key] = String(format: "#%02X%02X%02X", Int((rgb.redComponent * 255).rounded()), Int((rgb.greenComponent * 255).rounded()), Int((rgb.blueComponent * 255).rounded()))
                    }
                }), supportsOpacity: false).labelsHidden().accessibilityLabel(title).fixedSize()
                if key != "highlightColor" {
                    TextField("Light or dark", text: setting(key)).field(compact: true)
                        .frame(width: 140).accessibilityLabel(title + " hex value")
                }
            }
        }
    }

    private var paymentFields: some View {
        VStack(alignment: .leading, spacing: 24) {
            if schema["curatorAddress"] != nil || values["curatorAddress"] != nil {
                Labeled(title: "Rewards wallet", help: "The wallet that receives Croptop rewards from purchases on your site. Use an address you control. If left blank, the buyer receives those rewards.") {
                    paymentInput("curatorAddress", title: "Rewards wallet")
                        .frame(maxWidth: 440, alignment: .leading)
                }
            }
            VStack(alignment: .leading, spacing: 16) {
                VStack(alignment: .leading, spacing: 8) {
                    Text("Shop").font(Theme.formLabel)
                    Text(shopIntroduction)
                        .font(Theme.body(13)).foregroundColor(Theme.muted)
                }
                Button(openingShop ? "Opening…" : "Create shop") {
                    Task {
                        openingShop = true
                        defer { openingShop = false }
                        do {
                            let url = try await API.shared.openShop(siteID)
                            guard NSWorkspace.shared.open(url) else { throw APIError(message: "Could not open your browser.") }
                            notice = "Continue in your browser with a wallet extension. Confirmed shops appear here automatically."
                        } catch { self.error = error.localizedDescription }
                    }
                }.buttonStyle(BorderedButton()).disabled(openingShop)
                Text("Or enter an existing shop and set up its posting permissions below.").font(Theme.formHelp).foregroundColor(Theme.muted)
                environmentMenu(testnets: $shopTestnets, label: "Shop networks")
                ForEach(collectionKeys.filter { isTestnet($0) == shopTestnets }, id: \.self) { key in
                    HStack(alignment: .top, spacing: 16) {
                        Text(settingTitle(key)).font(Theme.formLabel)
                            .frame(width: 128, alignment: .leading).padding(.top, 7)
                        VStack(alignment: .leading, spacing: 6) {
                            paymentInput(key, title: settingTitle(key))
                            if let help = shopHelp(key), !help.isEmpty {
                                Text(help).font(Theme.formHelp).foregroundColor(Theme.muted)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }.frame(maxWidth: 440, alignment: .leading)
                    }
                }
                Button("Set up posting") {
                    Task {
                        openingShop = true
                        defer { openingShop = false }
                        do {
                            let targets = Dictionary(uniqueKeysWithValues: collectionKeys
                                .filter { $0.hasSuffix("CollectionAddress") && isTestnet($0) == shopTestnets }
                                .map { ($0, setting($0).wrappedValue.trimmingCharacters(in: .whitespacesAndNewlines)) }
                                .filter { !$0.1.isEmpty })
                            let category = setting("collectionCategory").wrappedValue.trimmingCharacters(in: .whitespacesAndNewlines)
                            let url = try await API.shared.openShopConnection(siteID, targets: targets, category: category.isEmpty ? "1" : category)
                            guard NSWorkspace.shared.open(url) else { throw APIError(message: "Could not open your browser.") }
                            notice = "Review posting setup across your shop’s networks in your browser."
                        } catch { self.error = error.localizedDescription }
                    }
                }.buttonStyle(BorderedButton()).disabled(openingShop)
            }
            if schema["collectionCategory"] != nil || values["collectionCategory"] != nil {
                Labeled(title: "Shop category", help: shopCategoryHelp) {
                    if schema["collectionCategory"] != nil {
                        TextField("0", text: setting("collectionCategory"))
                            .field(compact: true).frame(maxWidth: 140, alignment: .leading)
                    } else {
                        Text("Automatic").font(Theme.formText)
                    }
                }
            }
            DisclosureGroup("Network connections") {
                VStack(alignment: .leading, spacing: 16) {
                    Text("The servers your website uses to read blockchain data for each network. Keep the defaults unless you want to use another provider.")
                        .font(Theme.body(13)).foregroundColor(Theme.muted)
                    environmentMenu(testnets: $connectionTestnets, label: "Network connections")
                    ForEach(networkKeys.filter { isTestnet($0) == connectionTestnets }, id: \.self) { key in settingField(key) }
                }.padding(.top, 12)
            }.font(Theme.formText)
        }.frame(maxWidth: 584, alignment: .leading)
    }

    private var shopIntroduction: String {
        "Create and connect a shop to allow your audience to buy posts."
    }

    private var shopCategoryHelp: String {
        let explanation = "A category selects the shop’s rules for adding a post: who can add it, the minimum price, and limits on the number of copies."
        if schema["collectionCategory"] != nil {
            return explanation + " Enter the category number configured by your shop."
        }
        return explanation + " This template chooses the category automatically for the buyer adding the post."
    }

    private func environmentMenu(testnets: Binding<Bool>, label: String) -> some View {
        Menu {
            Button("Production") { testnets.wrappedValue = false }
            Button("Testnets") { testnets.wrappedValue = true }
        } label: {
            (Text(testnets.wrappedValue ? "Testnets" : "Production")
                + Text("  ")
                + Text(Image(systemName: "chevron.down")).font(.system(size: 10, weight: .semibold)))
                .font(Theme.formText).foregroundColor(Theme.ink)
        }
        .menuStyle(.borderlessButton).menuIndicator(.hidden).fixedSize()
        .accessibilityLabel(label).accessibilityValue(testnets.wrappedValue ? "Testnets" : "Production")
    }

    private func isTestnet(_ key: String) -> Bool {
        key.localizedCaseInsensitiveContains("sepolia") || key.localizedCaseInsensitiveContains("testnet")
    }

    private func shopHelp(_ key: String) -> String? {
        switch key {
        case "ethereumMainnetCollectionAddress", "ethereumSepoliaCollectionAddress": return nil
        default:
            guard let help = schema[key]?.description else { return nil }
            return help
                .replacingOccurrences(of: "(?i)\\bcollections\\b", with: "shops", options: .regularExpression)
                .replacingOccurrences(of: "(?i)\\bcollection\\b", with: "shop", options: .regularExpression)
        }
    }

    private func paymentInput(_ key: String, title: String) -> some View {
        TextField("0x…", text: setting(key)).field(compact: true).accessibilityLabel(title)
    }

    private var advancedFields: some View {
        VStack(alignment: .leading, spacing: 24) {
            VStack(alignment: .leading, spacing: 6) {
                Toggle("Ask search engines not to list this site", isOn: $privateSearch).toggleStyle(.checkbox).font(Theme.formLabel)
                Text("This is a request to search engines. It does not make the site private.").font(Theme.body(13)).foregroundColor(Theme.muted).padding(.leading, 20)
            }
            ExtensionSettings(packages: $extensions).disabled(busy)
            DisclosureGroup("Custom website code") {
                VStack(alignment: .leading, spacing: 16) {
                    Labeled(title: "Page head") { codeEditor($headCode) }
                    Labeled(title: "End of page", help: "Runs once per page load. Posts open without a new page load, so for anything per post, listen for the croptop:navigate event and fill event.detail.container.") { codeEditor($bodyCode) }
                }.padding(.top, 12)
            }.font(Theme.formText)
            HStack {
                Button("Template") { showTemplate = true }
                Link("Preview", destination: API.shared.siteFile(siteID, ""))
            }.buttonStyle(BorderedButton()).disabled(siteOperationInProgress)
            DisclosureGroup("Analytics") {
                VStack(alignment: .leading, spacing: 12) {
                    Labeled(title: "Site domain", help: "The domain you added in Plausible, such as jango.eth.sucks. Leave blank to turn analytics off.") {
                        TextField("Your site’s domain", text: $analyticsDomain).field(compact: true).frame(maxWidth: 440)
                    }
                    Labeled(title: "Analytics server", help: "Use plausible.io, or the domain of your own Plausible server.") {
                        TextField("plausible.io", text: $analyticsServer).field(compact: true).frame(maxWidth: 440)
                    }
                }
            }.font(Theme.formText)
            DisclosureGroup {
                VStack(alignment: .leading, spacing: 16) {
                    Labeled(title: "Back up your publishing keys", help: "This file contains both private keys in plain text. Anyone with it can publish. Save an encrypted copy. If you lose either key, you cannot move the site.") {
                        Button("Save key backup…") { Task { await exportKey() } }.buttonStyle(BorderedButton()).disabled(busy)
                    }
                    Divider()
                    if let site = original {
                        Labeled(title: "Move this site", help: "Publish both sites first and save encrypted backups of both key pairs. This permanently redirects the old address. Posts stay on the old site’s local copy.") {
                            VStack(alignment: .leading, spacing: 10) {
                                TextField("Destination IPNS key", text: $moveTarget).field(compact: true)
                                Button("Move this site…") { confirmMove = true }
                                    .buttonStyle(BorderedButton()).disabled(siteOperationInProgress || moveTarget.isEmpty)
                                    .alert("Permanently move this site?", isPresented: $confirmMove) {
                                        Button("Cancel", role: .cancel) {}
                                        Button("I have both backups. Move site", role: .destructive) {
                                            Task { await moveSite(site, to: moveTarget) }
                                        }
                                    } message: {
                                        Text("Redirect ipns://\(site.ipns) to ipns://\(moveTarget)? This cannot be undone.")
                                    }
                            }
                        }
                        Divider()
                    }
                    VStack(alignment: .leading, spacing: 10) {
                        Text("Remove this site’s local posts and publishing key from this computer.").font(Theme.formHelp).foregroundColor(Theme.muted)
                        Button { confirmDelete = true } label: { Text("Remove site…").foregroundColor(.red) }
                            .buttonStyle(BorderedButton()).disabled(siteOperationInProgress)
                    }
                }.padding(16).frame(maxWidth: 440, alignment: .leading)
                    .overlay(Rectangle().strokeBorder(Color.red, lineWidth: 1))
                    .padding(.top, 12)
            } label: {
                Text("Danger zone").foregroundColor(.red)
            }.font(Theme.formText)
        }
    }

    private var collectionKeys: [String] { Set(schema.keys).union(values.keys).filter { !["maintenanceMessage", "highlightColor", "backgroundColor", "foregroundColor", "curatorAddress", "collectionCategory"].contains($0) && schema[$0]?.advanced != true && !$0.hasSuffix("RPC") }.sorted() }
    private var networkKeys: [String] { Set(schema.keys).union(values.keys).filter { $0 != "collectionCategory" && (schema[$0]?.advanced == true || $0.hasSuffix("RPC")) }.sorted() }
    private func setting(_ key: String) -> Binding<String> { Binding(get: { values[key].map { String(describing: $0) } ?? "" }, set: { values[key] = $0 }) }
    private func settingTitle(_ key: String) -> String {
        schema[key]?.name ?? key.replacingOccurrences(of: "([a-z])([A-Z])", with: "$1 $2", options: .regularExpression).capitalized
    }
    private func settingField(_ key: String) -> some View {
        let title = settingTitle(key)
        return Labeled(title: title, help: schema[key]?.description) { TextField(title, text: setting(key)).field(compact: true).frame(maxWidth: 440) }
    }
    private func codeEditor(_ binding: Binding<String>) -> some View { TextEditor(text: binding).font(Theme.code).frame(height: 120).padding(8).fieldOutline() }
    private func copy(_ text: String) { NSPasteboard.general.clearContents(); NSPasteboard.general.setString(text, forType: .string); notice = "Address copied." }

    private func moveSite(_ site: Site, to target: String) async {
        managingSite = true
        error = nil
        notice = nil
        defer { managingSite = false }
        do {
            try await API.shared.moveSite(site.id, from: site.ipns, to: target)
            moveTarget = ""
            notice = "Site moved. Update any ENS contenthash in your wallet."
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func load() async {
        error = nil
        do {
            async let site = API.shared.site(siteID)
            async let settings = API.shared.templateSettings(siteID)
            async let metadata = API.shared.templateMetadata()
            async let choices = API.shared.gateways()
            let (s, v, m, g) = try await (site, settings, metadata, choices)
            name = s.name; about = s.about ?? ""; domain = s.domain ?? ""; gateway = s.croptopGateway ?? "crop.top"
            storage = s.storage
            storageChoiceChanged = false
            customDomain = s.croptopCustomDomain ?? ""
            freeName = SiteStorage.isCroptopHost(s.croptopHost) ? (s.croptopName ?? "") : ""
            extensions = s.croptopExtensions ?? []
            headCode = s.customCodeHead ?? ""; bodyCode = s.customCodeBodyEnd ?? ""; privateSearch = s.doNotIndex ?? false
            // A previously disabled site may retain a saved domain; keep its opt-out.
            analyticsDomain = s.plausibleEnabled == true ? (s.plausibleDomain ?? "") : ""
            analyticsServer = s.plausibleAPIServer ?? "plausible.io"
            values = v; originalValues = v; schema = m.settings ?? [:]; gateways = g; original = s
            if model.posts[siteID] == nil { await model.loadPosts(siteID) }
        } catch { self.error = error.localizedDescription }
    }
    private func refreshShopSettings() async {
        guard original != nil, !busy else { return }
        do {
            let remote = try await API.shared.templateSettings(siteID)
            var changed = false
            for key in remote.keys where key.hasSuffix("CollectionAddress") || key == "collectionCategory" {
                guard let value = remote[key],
                      !NSDictionary(dictionary: [key: value]).isEqual(to: [key: originalValues[key] ?? NSNull()]) else { continue }
                if NSDictionary(dictionary: [key: values[key] ?? NSNull()]).isEqual(to: [key: originalValues[key] ?? NSNull()]) {
                    values[key] = value
                }
                originalValues[key] = value
                changed = true
            }
            if changed {
                await model.load()
                notice = "Shop settings updated. Publish when you’re ready."
            }
        } catch { /* A temporary node outage must not discard unsaved edits. */ }
    }
    private func save(publish: Bool) {
        guard let original, !saveDisabled else { return }
        savingSettings = true; error = nil; notice = nil
        Task {
            defer { savingSettings = false }
            do {
                for key in ["backgroundColor", "foregroundColor"] {
                    guard let value = values[key] as? String else { continue }
                    let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
                    guard trimmed.isEmpty || SiteColor.hex(trimmed) != nil else {
                        throw APIError(message: "Enter a hex color such as #FFF8ED, or leave it blank for automatic colors.")
                    }
                    values[key] = trimmed
                }
                let trimmedDomain = domain.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !trimmedDomain.contains("://") && !trimmedDomain.contains("/") else { throw APIError(message: "Enter the name only, such as yoursite.eth.") }
                var changes: [String: Any] = ["name": name, "about": about, "domain": trimmedDomain, "gateway": gateway]
                if let host = SiteStorage.hostSettingChange(original: original, explicitlyChanged: storageChoiceChanged) { changes["host"] = host }
                if let choice = storage.settingChange(original: original, explicitlyChanged: storageChoiceChanged) { changes["storage"] = choice }
                let normalizedCustomDomain: String
                if customDomain.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    normalizedCustomDomain = ""
                } else if let hostname = CustomDomainConfiguration.normalizedHostname(customDomain) {
                    normalizedCustomDomain = hostname
                } else {
                    throw APIError(message: "Enter a domain name only, such as example.com or www.example.com.")
                }
                if normalizedCustomDomain != (original.croptopCustomDomain ?? "") { changes["customDomain"] = normalizedCustomDomain }
                var custom: [String: Any] = [:]
                custom["croptopExtensions"] = try original.extensionChange(extensions)
                if headCode != (original.customCodeHead ?? "") { custom["customCodeHead"] = headCode; custom["customCodeHeadEnabled"] = !headCode.isEmpty }
                if bodyCode != (original.customCodeBodyEnd ?? "") { custom["customCodeBodyEnd"] = bodyCode; custom["customCodeBodyEndEnabled"] = !bodyCode.isEmpty }
                if privateSearch != (original.doNotIndex ?? false) { custom["doNotIndex"] = privateSearch }
                analyticsDomain = analyticsDomain.trimmingCharacters(in: .whitespacesAndNewlines)
                let analyticsEnabled = !analyticsDomain.isEmpty
                if analyticsEnabled {
                    guard let serverURL = URL(string: "https://" + analyticsServer), serverURL.host == analyticsServer, !analyticsServer.contains("/"), !analyticsServer.contains("@") else { throw APIError(message: "Enter the analytics server’s domain only, such as plausible.io.") }
                }
                if analyticsEnabled != (original.plausibleEnabled ?? false) { custom["plausibleEnabled"] = analyticsEnabled }
                if analyticsDomain != (original.plausibleDomain ?? "") { custom["plausibleDomain"] = analyticsDomain }
                if analyticsServer != (original.plausibleAPIServer ?? "plausible.io") { custom["plausibleAPIServer"] = analyticsServer }
                if !custom.isEmpty { changes["custom"] = custom }
                try await API.shared.saveSite(siteID, values: changes)
                let saved = try await API.shared.site(siteID)
                guard saved.croptopStorage == storage.rawValue else {
                    throw APIError(message: "The connected background service needs updating to save your storage choice. Your storage choice has not been saved.")
                }
                if changes["host"] != nil && !SiteStorage.isCroptopHost(saved.croptopHost) {
                    throw APIError(message: "Your crop.top hosting choice was not saved. Please update the background service and try again.")
                }
                if changes["customDomain"] != nil {
                    guard (saved.croptopCustomDomain ?? "") == normalizedCustomDomain else {
                        throw APIError(message: "The connected background service needs updating to save your custom domain. Your domain has not been saved.")
                    }
                }
                if custom["croptopExtensions"] != nil && (saved.croptopExtensions ?? []) != extensions {
                    throw APIError(message: "Website extensions weren’t saved. Check that the background service is up to date.")
                }
                if custom.keys.contains(where: { $0.hasPrefix("plausible") }) {
                    guard (custom["plausibleEnabled"] == nil || saved.plausibleEnabled == analyticsEnabled), (custom["plausibleDomain"] == nil || saved.plausibleDomain == analyticsDomain), (custom["plausibleAPIServer"] == nil || saved.plausibleAPIServer == analyticsServer) else {
                        throw APIError(message: "The connected background service needs updating to save Plausible settings. Your analytics changes have not been saved.")
                    }
                }
                let settingsChanges = values.filter { key, value in
                    !NSDictionary(dictionary: [key: value]).isEqual(to: [key: originalValues[key] ?? NSNull()])
                }
                if !settingsChanges.isEmpty { try await API.shared.saveTemplateSettings(siteID, values: settingsChanges) }
                if let avatar { try await API.shared.saveAvatar(siteID, file: avatar) }
                await model.load(); model.screen = .site(siteID)
                if publish { model.publish(siteID) } else { model.toast("Settings saved. Publish when you’re ready.") }
            } catch { self.error = error.localizedDescription + " Changes already saved are kept; you can retry." }
        }
    }
    private func claim() async {
        guard !saveDisabled, usesCroptop, original.map({ $0.storage.usesCroptop(original: $0) }) == true else { return }
        claiming = true; claimError = nil; claimNotice = nil
        let requestedName = freeName.trimmingCharacters(in: .whitespacesAndNewlines)
        let requestedHost = SiteStorage.publishingHost
        defer { claiming = false }
        do {
            try await API.shared.saveSite(siteID, values: ["host": requestedHost])
            let site = try await API.shared.claimName(siteID, name: requestedName)
            let claimed = site.croptopName ?? requestedName
            claimNotice = "Claimed crop.top/" + claimed + ". Publish to put your site there."
            await model.load()
        } catch { claimError = error.localizedDescription }
    }
    private func exportKey() async {
        let panel = NSSavePanel(); panel.nameFieldStringValue = name.replacingOccurrences(of: "/", with: "-") + ".pem"
        guard panel.runModal() == .OK, let url = panel.url else { return }
        do { try await API.shared.exportKey(siteID).write(to: url, options: .atomic); notice = "Both publishing keys saved in plain text. Keep an encrypted copy." }
        catch { self.error = error.localizedDescription }
    }
    private func removeSite() async {
        guard !siteOperationInProgress else { return }
        managingSite = true
        defer { managingSite = false }
        do { try await API.shared.deleteSite(siteID); await model.load(); model.screen = .feed }
        catch { self.error = error.localizedDescription }
    }
}
