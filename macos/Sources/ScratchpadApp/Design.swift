import Foundation

enum ReceiptLabels {
    static func when(_ timestamp: String) -> String {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        let date =
            formatter.date(from: timestamp)
            ?? {
                formatter.formatOptions = [.withInternetDateTime]
                return formatter.date(from: timestamp)
            }()
        guard let date else { return timestamp }
        return date.formatted(.relative(presentation: .named, unitsStyle: .abbreviated))
    }
}
