package dev.mygo

import android.text.InputType
import org.junit.Assert.assertEquals
import org.junit.Test

class InputTypeTest {
    private fun of(keyboard: String = "", capitalize: String = "", autocorrect: String = "", maker: String = "samsung") =
        inputType(SetTextInputCall(multiline = true, keyboard = keyboard, capitalize = capitalize, autocorrect = autocorrect), maker)

    private val lines = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_MULTI_LINE

    // A terminal wants each key as it is typed. NO_SUGGESTIONS alone does not
    // stop every keyboard.
    @Test fun nothingChangesTheText() {
        val t = of(capitalize = "none", autocorrect = "off")
        assertEquals(lines or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS or InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD, t)
    }

    // OPPO's systems open their own keyboard for a password.
    @Test fun aSystemWithItsOwnPasswordKeyboardGetsPlainText() {
        for (maker in listOf("OPPO", "OnePlus", "realme")) {
            assertEquals(lines or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS, of(capitalize = "none", autocorrect = "off", maker = maker))
        }
    }

    @Test fun writingKeepsItsHelp() {
        assertEquals(lines or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES or InputType.TYPE_TEXT_FLAG_AUTO_CORRECT, of())
        assertEquals(lines or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS, of(autocorrect = "off"))
        assertEquals(lines or InputType.TYPE_TEXT_FLAG_AUTO_CORRECT, of(capitalize = "none"))
    }

    @Test fun otherKeyboardsKeepTheirKind() {
        val t = of(keyboard = "url", capitalize = "none", autocorrect = "off")
        assertEquals(InputType.TYPE_TEXT_VARIATION_URI, t and InputType.TYPE_MASK_VARIATION)
    }
}
