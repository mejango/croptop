import SwiftUI

// Keep punctuation intact while typing. Normalize topics only when saving.
struct ImageSearchDraft: Equatable {
    let digest: String
    var topics: String
    var text: String

    init(_ value: ImageSearchOverride) {
        digest = value.digest
        topics = value.labels.joined(separator: ", ")
        text = value.text
    }

    var value: ImageSearchOverride {
        ImageSearchOverride(digest: digest, labels: EditorTags.list(topics), text: text)
    }

    static func field(_ drafts: [String: Self], original: [String: ImageSearchOverride],
                      removing: Set<String>) throws -> String? {
        let current = drafts.filter { !removing.contains($0.key) }.mapValues(\.value)
        guard current != original.filter({ !removing.contains($0.key) }) else { return nil }
        return String(decoding: try JSONEncoder().encode(current), as: UTF8.self)
    }
}

struct ImageSearchDetails: View {
    @ObservedObject var images: ImageSearch
    let site: String
    let post: String
    let name: String
    @Binding var edit: ImageSearchDraft?
    @State private var record: ImageRecord?
    @State private var expanded = false
    @State private var suggestions: [String] = []

    var body: some View {
        DisclosureGroup(isExpanded: $expanded) {
            if let record {
                let automatic = ImageSearchDraft(record.automatic)
                let draft = Binding<ImageSearchDraft>(
                    get: {
                        guard let edit, edit.digest == automatic.digest else { return automatic }
                        return edit
                    },
                    set: { edit = $0 == automatic ? nil : $0 }
                )
                VStack(alignment: .leading, spacing: 8) {
                    Text("Topics").font(Theme.formLabel)
                    TextField("Separate topics with commas", text: draft.topics).field()
                        .accessibilityLabel("Image topics")
                    let remaining = suggestions.filter { !draft.wrappedValue.value.labels.contains($0) }
                    if !remaining.isEmpty {
                        ChipFlowLayout(spacing: 6) {
                            Text("Possible topics").font(Theme.formHelp)
                            ForEach(remaining, id: \.self) { topic in
                                TagChip(title: "+ " + topic) {
                                    draft.topics.wrappedValue = EditorTags.adding(topic, to: draft.wrappedValue.topics)
                                }
                            }
                        }
                    }
                    HStack {
                        Text("Recognized text").font(Theme.formLabel)
                        if draft.wrappedValue.text.isEmpty && automatic.text.isEmpty {
                            Text("None detected").font(Theme.formHelp).foregroundColor(Theme.muted)
                        }
                    }
                    TextEditor(text: draft.text).font(Theme.body(14))
                        .frame(height: 88).padding(6).fieldOutline()
                        .accessibilityLabel("Recognized text")
                    HStack {
                        Text("Published with this post for search.").font(Theme.formHelp).foregroundColor(Theme.muted)
                        Spacer()
                        if edit != nil {
                            Button("Reset to automatic") { edit = nil }.buttonStyle(.hover)
                        }
                    }
                }.padding(.vertical, 8)
            } else {
                Text(images.visualStatus.isEmpty ? (images.busy ? "Indexing images…" : "Image analysis unavailable.") : images.visualStatus)
                    .font(Theme.formHelp).foregroundColor(Theme.muted)
            }
        } label: {
            HStack {
                Text("Image search").font(Theme.body(14))
                if let record {
                    let saved = edit.flatMap { $0.digest == record.digest ? $0 : nil }
                    let topics = saved?.topics ?? record.automatic.labels.joined(separator: ", ")
                    let fallback = saved != nil ? "Edited" : (record.automatic.text.isEmpty ? "No automatic matches" : "Text detected")
                    let pending = saved == nil && !images.visualStatus.isEmpty
                    Text(topics.isEmpty ? (pending ? images.visualStatus : fallback) : topics)
                        .font(Theme.formHelp).foregroundColor(Theme.muted).lineLimit(1)
                }
            }
        }
        .task(id: images.revision) {
            let records = await images.indexedImages(site: site, post: post, filename: name)
            guard !Task.isCancelled else { return }
            record = records.first
        }
        .task(id: expanded ? record?.automatic : nil) {
            suggestions = []
            guard expanded, let record else { return }
            let topics = await images.tentativeTopics(record)
            guard !Task.isCancelled else { return }
            suggestions = topics
        }
    }
}
