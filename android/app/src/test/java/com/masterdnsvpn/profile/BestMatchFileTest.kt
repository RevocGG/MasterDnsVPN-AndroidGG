package com.masterdnsvpn.profile

import org.junit.Assert.assertEquals
import org.junit.Test

class BestMatchFileTest {
    @Test
    fun parserOmitsCommentsAndBlankLinesAndTrimsResolverLines() {
        val parsed = BestMatchFile.parse(
            "# Best Match cache\n\n  1.1.1.1:53  \n# ignored\n  8.8.8.8:53\n"
        )

        assertEquals("1.1.1.1:53\n8.8.8.8:53", parsed)
    }
}