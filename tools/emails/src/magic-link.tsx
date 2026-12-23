import { Text } from 'react-email';

import { Layout } from './layout';
import { Action, Code, FallbackLink, Heading, Paragraph } from './parts';
import { color } from './theme';

export type MagicLinkProps = {
  email: string;
  url: string;
  code: string;
  validMinutes: string;
};

type Copy = { preview: string; heading: string; intro: string; action: string; footer: string };

/** Sign-in and sign-up share this email; only the words differ. */
export function MagicLinkEmail({ email, url, code, validMinutes, copy }: MagicLinkProps & { copy: Copy }) {
  return (
    <Layout preview={copy.preview} footer={copy.footer}>
      <Heading>{copy.heading}</Heading>
      <Paragraph>{copy.intro}</Paragraph>
      <Action href={url} label={copy.action} />
      <FallbackLink href={url} />
      <Paragraph muted>On another device? Enter this code on the sign-in page instead.</Paragraph>
      <Code code={code} />
      <Text className="tn-muted" style={{ margin: '0 0 24px', fontSize: '13px', lineHeight: '20px', color: color.muted, textAlign: 'center' }}>
        The link and the code work once, for {validMinutes} minutes.
      </Text>
      <Paragraph muted>Never share this code. Tern will never ask you for it.</Paragraph>
    </Layout>
  );
}

export const previewProps = {
  email: 'ann@example.com',
  url: 'https://app.tern.li/verify?token=EXAMPLETOKEN',
  code: '482913',
  validMinutes: '15',
} satisfies MagicLinkProps;
