"""Tests for the message-to-speech pipeline. Run: python -m unittest discover -s tts"""

import unittest

import textproc as t


def said(text, **kw):
    """The final spoken text and languages for a message."""
    segs = t.prepare(text, **kw)
    return " ".join(s.text for s in segs), [s.lang for s in segs]


class LanguageTests(unittest.TestCase):
    def test_detects_each_sentence(self):
        _, langs = said("Habari zenu wasee, niko sawa kabisa. I will send you the link later tonight.")
        self.assertEqual(langs, ["sw", "en"])

    def test_chat_phrases(self):
        self.assertEqual(said("sawa bro")[1], ["sw"])
        self.assertEqual(said("what are you guys doing tonight?")[1], ["en"])
        self.assertEqual(said("Mambo vipi")[1], ["sw"])

    def test_forced_language(self):
        self.assertEqual(said("Habari yako", lang="en")[1], ["en"])


class CleanupTests(unittest.TestCase):
    def test_slang_and_laughter(self):
        text, _ = said("lmaooo gg wp")
        self.assertEqual(text, "haha good game well played")

    def test_repeated_letters_and_punctuation(self):
        self.assertEqual(said("nooooo!!!")[0], "noo!")

    def test_markdown_is_stripped(self):
        self.assertEqual(said("**hello** _there_ ~~friend~~")[0], "hello there friend")
        self.assertEqual(said("> quoted text")[0], "quoted text")

    def test_snake_case_is_left_alone(self):
        self.assertIn("my_var", said("look at my_var please")[0])

    def test_spoilers_and_code(self):
        self.assertEqual(said("the ending is ||he dies||")[0], "the ending is a spoiler")
        self.assertIn("a code block", said("try this ```print(1)``` ok")[0])


class EmojiTests(unittest.TestCase):
    def test_known_emoji_by_language(self):
        self.assertEqual(said("that was great 🔥")[0], "that was great fire")
        self.assertEqual(said("hiyo ni moto sana 🔥")[0], "hiyo ni moto sana moto")

    def test_repeats_said_once(self):
        self.assertEqual(said("😂😂😂😂")[0], "haha")

    def test_unknown_emoji_uses_its_name(self):
        self.assertEqual(said("🦒")[0], "giraffe")

    def test_custom_emoji(self):
        self.assertEqual(said("<:KEKW:123456789> nice")[0], "haha nice")
        self.assertEqual(said("<a:dancing_cat:987654321>")[0], "dancing cat")

    def test_emoji_only_sentence_takes_neighbour_language(self):
        _, langs = said("Habari zenu wasee. 😂")
        self.assertEqual(set(langs), {"sw"})


class LinkTests(unittest.TestCase):
    def test_tenor_gif_alone_is_sent(self):
        text, _ = said("https://tenor.com/view/cat-dancing-gif-12345678", speaker="Danny", lang="en")
        self.assertEqual(text, "Danny sent a GIF of cat dancing.")

    def test_giphy_gif(self):
        text, _ = said("https://giphy.com/gifs/funny-dog-abcdEFGH1234", lang="en")
        self.assertEqual(text, "Sent a GIF of funny dog.")

    def test_link_inside_sentence(self):
        self.assertEqual(said("watch this https://youtu.be/xyz now")[0], "watch this a YouTube link now")

    def test_masked_link_reads_label(self):
        self.assertEqual(said("see [the docs](https://example.com/x)")[0], "see the docs")


class MentionTests(unittest.TestCase):
    def test_everyone_and_here(self):
        self.assertEqual(said("@everyone come online")[0], "everyone come online")
        self.assertEqual(said("@here mko wapi")[0], "wote hapa mko wapi")

    def test_unresolved_mentions_are_dropped(self):
        self.assertEqual(said("hi <@123> and <@&456> in <#789>")[0], "hi and in")


class SpeakerTests(unittest.TestCase):
    def test_said_in_message_language(self):
        self.assertEqual(said("hello there", speaker="Danny")[0], "Danny said, hello there")
        self.assertEqual(said("niko njiani", speaker="Danny")[0], "Danny amesema, niko njiani")

    def test_reply(self):
        text, _ = said("I agree", speaker="Danny", reply_to="Brian")
        self.assertEqual(text, "Danny replied to Brian, I agree")

    def test_attachments_only(self):
        text, _ = said("", speaker="Danny", lang="en",
                       attachments=[{"kind": "image"}, {"kind": "image"}, {"kind": "sticker", "name": "wave"}])
        self.assertEqual(text, "Danny sent 2 images and a wave sticker.")

    def test_attachments_in_swahili(self):
        text, _ = said("", speaker="Danny", lang="sw", attachments=[{"kind": "voice"}])
        self.assertEqual(text, "Danny ametuma ujumbe wa sauti.")

    def test_text_and_attachment(self):
        text, _ = said("check this out", speaker="Danny", attachments=[{"kind": "video"}])
        self.assertEqual(text, "Danny said, check this out And sent a video.")

    def test_names_are_cleaned(self):
        self.assertEqual(t.speakable_name("xX_Danny254_Xx 🔥"), "Danny")
        self.assertEqual(t.speakable_name("big_brian"), "big brian")
        self.assertEqual(t.speakable_name("CoolCat"), "Cool Cat")

    def test_nothing_to_say(self):
        self.assertEqual(t.prepare("   "), [])


if __name__ == "__main__":
    unittest.main()
