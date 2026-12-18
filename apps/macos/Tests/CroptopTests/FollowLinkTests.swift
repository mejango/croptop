import XCTest
@testable import Croptop

final class FollowLinkTests: XCTestCase {
    @MainActor
    func testOnlyDirectSiteKeysPrefillFollow() async {
        let key = "k51qzi5uqu5dhxiwvl4xx3sco13y50yoo28rbhe3sneirnj2qatinx75qpsqtb"
        let link = "croptop://follow/" + key
        XCTAssertEqual(AppDelegate.followAddress(URL(string: link)!), key)
        for invalid in [link + "/post", link + "?confirm=true", link + "#a", "croptop://follow/example.eth",
                        "https://follow/" + key, "croptop://other/" + key, "file:///tmp/photo.jpg"] {
            XCTAssertNil(AppDelegate.followAddress(URL(string: invalid)!))
        }
    }
}
