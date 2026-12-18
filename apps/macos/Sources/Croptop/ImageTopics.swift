import CryptoKit
import Foundation

struct TopicSuggestion: Identifiable {
    let id: String
    let name: String
    let evidence: String

    static func infer(text: String, labels: [String], vocabulary: [String], identity: String, edited: Bool = false) -> [Self] {
        let words = text.split(whereSeparator: \.isWhitespace).joined(separator: " ")
        var topics = [Self]()
        var used = Set<String>()
        func suggest(_ name: String, _ evidence: String) {
            guard !name.isEmpty, used.insert(name.lowercased()).inserted else { return }
            let id = SHA256.hash(data: Data((identity + "\0" + name.lowercased()).utf8))
            topics.append(Self(id: Data(id).base64EncodedString(), name: name, evidence: evidence))
        }
        if words.localizedCaseInsensitiveContains("now the owner"),
           words.firstMatch(of: #/[\w-]+\.eth\b/#.ignoresCase()) != nil {
            suggest("ENS registration", "The image contains an .eth name and “now the owner”.")
        }
        for name in vocabulary.sorted() where name.count >= 3 && name.count <= 64 {
            let pattern = "(?i)(?<![\\p{L}\\p{N}])" + NSRegularExpression.escapedPattern(for: name) + "(?![\\p{L}\\p{N}])"
            if words.range(of: pattern, options: .regularExpression) != nil {
                suggest(name, "Text in the image matches this site's tag “\(name)”.")
            }
        }
        for label in labels where !["document", "printed page", "structure"].contains(label) {
            suggest(label, edited ? "Saved image topic “\(label)”." : "The image classifier suggested “\(label)”.")
        }
        return topics
    }
}

struct ImageMatch {
    let record: ImageRecord
    let kind: String
    let summary: String
}

extension ImageArchive {
    func classify(_ records: [ImageRecord], vocabulary: [String: [String]]) throws -> [String: [TopicSuggestion]] {
        var result: [String: [TopicSuggestion]] = [:]
        for record in records {
            try Task.checkCancellation()
            let key = record.item.id + "/" + record.digest
            result[record.topicKey] = TopicSuggestion.infer(text: record.text, labels: record.labels,
                vocabulary: vocabulary[record.item.siteID ?? ""] ?? [], identity: key,
                edited: record.labels != record.automatic.labels)
        }
        return result
    }

    func matches(_ records: [ImageRecord], topics: [String: [TopicSuggestion]], query: PostQuery,
                 useRelatedWords: Bool = true) -> [ImageMatch] {
        let terms = query.text.matches(of: #/"[^"]+"|[^\s"]+/#).map {
            String($0.output).trimmingCharacters(in: CharacterSet(charactersIn: "\""))
        }
        guard !terms.isEmpty, query.scope.includesOwned else { return [] }
        let candidates = records.filter { record in
            if case .site(let id) = query.scope { return id == record.item.siteID }
            return true
        }
        let related = useRelatedWords && terms.count == 1 && !query.text.contains("\"")
            ? relatedLabels(terms[0], labels: Set(candidates.flatMap(\.labels))) : []
        var direct = [ImageMatch](), inferred = [ImageMatch]()
        for record in candidates {
            if Task.isCancelled { return [] }
            let words = record.text.split(whereSeparator: \.isWhitespace).joined(separator: " ")
            let suggestions = topics[record.topicKey] ?? []
            if terms.allSatisfy({ words.localizedCaseInsensitiveContains($0) }) {
                let pos = words.range(of: terms[0], options: .caseInsensitive)?.lowerBound ?? words.startIndex
                let start = words.index(pos, offsetBy: -60, limitedBy: words.startIndex) ?? words.startIndex
                direct.append(ImageMatch(record: record, kind: "Text in image", summary: String(words[start...].prefix(220))))
            } else if terms.allSatisfy({ term in
                words.localizedCaseInsensitiveContains(term) || record.labels.contains { $0.localizedCaseInsensitiveContains(term) }
            }) {
                direct.append(ImageMatch(record: record, kind: "Image topic", summary: record.labels.joined(separator: ", ")))
            } else if let topic = suggestions.first(where: { suggestion in
                terms.allSatisfy { suggestion.name.localizedCaseInsensitiveContains($0) || words.localizedCaseInsensitiveContains($0) }
            }) {
                inferred.append(ImageMatch(record: record, kind: "Suggested topic", summary: topic.name + " — " + topic.evidence))
            } else if let label = record.labels.first(where: related.contains) {
                inferred.append(ImageMatch(record: record, kind: "Related image", summary: label))
            }
        }
        return (direct + inferred).filter { !current([$0.record]).isEmpty }
    }
}
