import type { ReactNode } from 'react';
import { Body, Column, Container, Head, Html, Preview, Row, Section, Text } from 'react-email';

import { color, css, font } from './theme';

const small = { fontSize: '12px', lineHeight: '18px', color: color.faint };

/** The frame every Tern email shares: wordmark, white card, footer. */
export function Layout({ preview, footer, children }: { preview: string; footer: ReactNode; children: ReactNode }) {
  return (
    <Html lang="en" dir="ltr">
      <Head>
        <meta name="color-scheme" content="light dark" />
        <meta name="supported-color-schemes" content="light dark" />
        <style>{css}</style>
      </Head>
      <Preview>{preview}</Preview>
      <Body className="tn-page" style={{ margin: 0, padding: 0, backgroundColor: color.page }}>
        <Section className="tn-page" style={{ padding: '32px 12px', backgroundColor: color.page, fontFamily: font }}>
          <Container style={{ maxWidth: '520px', margin: '0 auto' }}>
            <Lockup />
            <Section
              className="tn-card"
              style={{ backgroundColor: color.card, border: `1px solid ${color.line}`, padding: '32px 32px 16px' }}
            >
              {children}
            </Section>
            <Section style={{ padding: '20px 0 0' }}>
              <Text className="tn-faint" style={{ ...small, margin: '0 0 8px' }}>
                {footer}
              </Text>
              <Text className="tn-faint" style={{ ...small, margin: 0 }}>
                Tern, open-source link management
              </Text>
            </Section>
          </Container>
        </Section>
      </Body>
    </Html>
  );
}

/**
 * The coral tile and "tern", in table cells and text so it shows without
 * loading images, which many clients block.
 */
function Lockup() {
  return (
    <Section style={{ margin: '0 0 20px' }}>
      <Row style={{ width: 'auto' }}>
        <Column style={{ width: '24px', height: '24px', backgroundColor: color.coral }} />
        <Column className="tn-ink" style={{ paddingLeft: '10px', fontSize: '20px', letterSpacing: '-0.6px', color: color.ink }}>
          tern
        </Column>
      </Row>
    </Section>
  );
}
