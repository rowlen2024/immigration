"""原稿 HTML 导出回归，不访问网络或数据库。"""
import runpy
import unittest
from hashlib import sha256
from pathlib import Path

apply = runpy.run_path(str(Path(__file__).with_name('correction-markup.py')))['apply']


def change(line, quote, fix):
    return dict(line=line, quote=quote, fix=fix)


def sample(html, *lines):
    return dict(id=1, title='提交期限', sha=sha256(html.encode()).hexdigest(), lines=list(lines))


class MarkupTests(unittest.TestCase):
    def test_one_transaction_title_many_lines_and_duplicate_text(self):
        html = '<p>三天</p>\r\n<P class="red">三天办理，费用十元</P>\n<p>三天</p>'
        article = sample(html, '三天', '三天办理，费用十元', '三天')
        updates = [change(2, '十元', '十五元'), change(0, '提交', '申请'),
                   change(2, '三天', '二十天'), change(3, '三天', '一天')]
        self.assertEqual(apply(article, html, updates),
                         ('申请期限', html.replace('三天办理，费用十元', '二十天办理，费用十五元').replace(
                             '\n<p>三天', '\n<p>一天')))
        self.assertEqual(article['lines'][1], '三天办理，费用十元')
        self.assertEqual(article['title'], '提交期限')

    def test_untouched_text_and_entities_are_byte_exact(self):
        html = ('<p data-label="三天">甲&nbsp;乙 &amp; &#x26; &#38; 😀 三天</p>'
                '<!--三天--><script>var item = "三天"</script><style>/*三天*/</style>'
                '<noscript><p>三天</p></noscript><IMG alt="三天" src="/image"/>')
        article = sample(html, '甲 乙 & & & 😀 三天')
        self.assertEqual(apply(article, html, []), (article['title'], html))
        _, updated = apply(article, html, [change(1, '甲 乙 & & & 😀 三天', '甲 乙 & & & 😀 五天')])
        self.assertEqual(updated, html.replace('😀 三天', '😀 五天'))

    def test_inline_and_table(self):
        html = ('<table><tr><td><strong>首</strong><i>次</i>提交</td>'
                '<td>先付<b>100</b>万</td></tr></table>')
        article = sample(html, '首次提交 先付 100 万')
        edits = [change(1, '首次提交', '再次递交'), change(1, '先付 100 万', '先付 110 万')]
        _, updated = apply(article, html, edits)
        self.assertEqual(updated, html.replace('首', '再').replace('提交', '递交').replace('100', '110'))

    def test_inline_replacement_distributed_across_nodes(self):
        html = '<p>原价<strong>壹</strong><em>佰</em>元</p>'
        _, updated = apply(sample(html, '原价壹佰元'), html, [change(1, '壹佰', '五十')])
        self.assertEqual(updated, '<p>原价<strong>五</strong><em>十</em>元</p>')

    def test_entity_is_text_and_new_markup_escaped(self):
        html = '<p>尚需&#x4e09;天</p>'
        _, updated = apply(sample(html, '尚需三天'), html, [change(1, '三', '<三&四>')])
        self.assertEqual(updated, '<p>尚需&lt;&#x4e09;&amp;四&gt;天</p>')
        _, updated = apply(sample(html, '尚需三天'), html, [change(1, '三', '一')])
        self.assertEqual(updated, '<p>尚需一天</p>')

    def test_nonbreaking_spaces_and_newlines(self):
        html = '<p>期限&nbsp; <b>10</b>  天\n起算\x1e</p>'
        _, updated = apply(sample(html, '期限 10 天 起算\x1e'), html, [change(1, '期限 10 天 起算', '期限 15 天 起算')])
        self.assertEqual(updated, html.replace('10', '15'))

    def test_preserve_contacts(self):
        html = '<p>三天。联系 hello@example.test，微信号：sample-name。</p>'
        article = sample(html, html[3:-4])
        _, updated = apply(article, html, [change(1, '三天', '五天')])
        self.assertEqual(updated, html.replace('三天', '五天'))
        for text in ('hello', 'sample-name'):
            with self.assertRaisesRegex(ValueError, '联系'):
                apply(article, html, [change(1, text, 'other')])

    def test_version_and_global_text_must_match(self):
        html = '<p>三天</p>'
        with self.assertRaisesRegex(ValueError, '指纹'):
            apply(sample(html, '三天'), html + ' ', [])
        with self.assertRaisesRegex(ValueError, '全文'):
            apply(sample(html, '五天'), html, [])

    def test_reject_conflicts_deleted_chars_and_mask(self):
        html = '甲三天三天三'
        article = sample(html, html)
        for updates in ([change(1, '甲三', '三'), change(1, '三天三天', '几天')],
                        [change(1, '三天三', '四天')], [change(1, '甲', '')],
                        [change(0, '期限', '【联系方式已隐藏】')], [change(False, '甲', '丁')],
                        [change(-1, '甲', '丁')], [change(1, '乙', '丁')]):
            with self.assertRaises(ValueError):
                apply(article, html, updates)

    def test_whitespace_ambiguity(self):
        html = '三天和三天'
        with self.assertRaisesRegex(ValueError, '歧义'):
            apply(sample(html, '三 天和三天'), html, [change(1, '三 天', '四天')])

    def test_structural_ambiguity(self):
        html = '<tr><td>甲</td><td>乙</td></tr>'
        with self.assertRaisesRegex(ValueError, '分界'):
            apply(sample(html, '甲乙'), html, [change(1, '甲乙', '甲补充乙')])

    def test_contact_split_in_sample(self):
        html = '<p>邮件 <b>team</b>@example.test</p>'
        with self.assertRaisesRegex(ValueError, '联系'):
            apply(sample(html, '邮件 team', '@example.test'), html, [change(1, 'team', 'other')])

    def test_cannot_rewrite_across_cell_link_or_media(self):
        for separator in ('</td><td>', '<img src="a">', '<a href="/">', '<br>'):
            html = '直接' + separator + '领取'
            with self.assertRaisesRegex(ValueError, '结构'):
                apply(sample(html, '直接领取'), html, [change(1, '直接领取', '发放')])

    def test_refuse_new_tag_formed_from_raw_less_than(self):
        html = '甲<1>乙'
        with self.assertRaisesRegex(ValueError, '导出'):
            apply(sample(html, html), html, [change(1, '1', 'b')])

    def test_entity_cannot_be_split(self):
        html = '<p>&fjlig;</p>'
        with self.assertRaisesRegex(ValueError, '实体'):
            apply(sample(html, 'fj'), html, [change(1, 'f', 's')])


if __name__ == '__main__':
    unittest.main()
