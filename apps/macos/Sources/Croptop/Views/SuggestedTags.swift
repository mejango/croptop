import CryptoKit
import SwiftUI

struct SuggestedTags: View {
    @ObservedObject var images: ImageSearch
    let site: String
    let post: String
    @Binding var tags: String
    @State private var suggestions: [TopicSuggestion] = []
    @State private var names: [String: String] = [:]
    @State private var dismissed: Set<String> = []

    static let dismissalKey = "dismissedImageTopics"

    static func key(site: String, post: String, suggestion: String) -> String {
        let data = Data("\(site)\0\(post)\0\(suggestion)".utf8)
        return Data(SHA256.hash(data: data)).base64EncodedString()
    }

    private func key(_ topic: TopicSuggestion) -> String {
        Self.key(site: site, post: post, suggestion: topic.id)
    }

    static func valid(_ name: String, tags: String) -> Bool {
        let value = name.trimmingCharacters(in: .whitespacesAndNewlines)
        return !value.isEmpty && !value.contains(",") && !EditorTags.list(tags).contains(value)
    }

    private func name(_ topic: TopicSuggestion) -> String { names[topic.id] ?? topic.name }

    private func add(_ accepted: [TopicSuggestion]) {
        tags = EditorTags.adding(accepted.map(name).joined(separator: ", "), to: tags)
        suggestions.removeAll { topic in accepted.contains { $0.id == topic.id } }
    }

    var body: some View {
        let selected = EditorTags.list(tags)
        let visible = suggestions.filter { !dismissed.contains(key($0)) && !selected.contains($0.name) }
        VStack(alignment: .leading, spacing: 12) {
            if images.enabled && !visible.isEmpty {
                Text("Suggested tags").font(Theme.formLabel)
                Text("Only you can see these suggestions. Tags you add become public when you publish. Earlier copies may remain available.")
                    .font(Theme.formHelp).foregroundColor(Theme.muted)
                ForEach(visible) { topic in
                    VStack(alignment: .leading, spacing: 4) {
                        Text(topic.evidence).font(Theme.formHelp).textSelection(.enabled)
                        HStack {
                            TextField("Tag", text: Binding(get: { name(topic) }, set: { names[topic.id] = $0 })).field()
                            Button("Add") { add([topic]) }
                                .disabled(!Self.valid(name(topic), tags: tags))
                            Button("Dismiss") {
                                dismissed.insert(key(topic))
                                UserDefaults.standard.set(Array(dismissed), forKey: Self.dismissalKey)
                            }
                        }
                    }
                }
                if visible.count > 1 {
                    Button("Add all \(visible.count) tags") { add(visible) }
                        .disabled(!visible.allSatisfy { Self.valid(name($0), tags: tags) })
                }
            }
        }
        .task(id: images.revision) {
            dismissed = Set(UserDefaults.standard.stringArray(forKey: Self.dismissalKey) ?? [])
            guard images.enabled else { suggestions = []; names = [:]; return }
            let next = await images.suggestions(site: site, post: post)
            guard !Task.isCancelled else { return }
            suggestions = next
        }
    }
}
