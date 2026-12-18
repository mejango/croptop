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
    @State private var automatic: ImageSearchDraft?

    var body: some View {
        DisclosureGroup {
            if let automatic {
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
                    Text("Recognized text").font(Theme.formLabel)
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
                Text(images.busy ? "Indexing images…" : "Image analysis unavailable.")
                    .font(Theme.formHelp).foregroundColor(Theme.muted)
            }
        } label: {
            HStack {
                Text("Image search").font(Theme.body(14))
                if automatic != nil {
                    Text(edit == nil ? "Automatic" : "Edited").font(Theme.formHelp).foregroundColor(Theme.muted)
                }
            }
        }
        .task(id: images.revision) {
            let records = await images.indexedImages(site: site, post: post, filename: name)
            guard !Task.isCancelled else { return }
            automatic = records.first.map { ImageSearchDraft($0.automatic) }
        }
    }
}
