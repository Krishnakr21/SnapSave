import React from 'react';

export default function SeoStructuredData() {
  const webAppSchema = {
    '@context': 'https://schema.org',
    '@type': 'WebApplication',
    'name': 'SnapSave - Best Instagram Video & Reels Downloader',
    'url': 'https://snapsave.app',
    'description': 'Free online Instagram Downloader to download Instagram videos, Reels, Photos, Stories, Highlights, and IGTV in High Definition 4K/1080p.',
    'applicationCategory': 'MultimediaApplication',
    'operatingSystem': 'All (Windows, macOS, Linux, iOS, Android)',
    'offers': {
      '@type': 'Offer',
      'price': '0',
      'priceCurrency': 'USD',
    },
    'aggregateRating': {
      '@type': 'AggregateRating',
      'ratingValue': '4.9',
      'ratingCount': '142850',
    },
  };

  const faqSchema = {
    '@context': 'https://schema.org',
    '@type': 'FAQPage',
    'mainEntity': [
      {
        '@type': 'Question',
        'name': 'What is SnapSave?',
        'acceptedAnswer': {
          '@type': 'Answer',
          'text': 'SnapSave is the ultimate online tool to download Instagram Videos, Reels, Photos, Stories, IGTV, and Audio files directly to your phone, tablet, or desktop in original full high resolution (1080p / 4K) for 100% free without installing any app.',
        },
      },
      {
        '@type': 'Question',
        'name': 'How do I download Instagram Reels or Videos using SnapSave?',
        'acceptedAnswer': {
          '@type': 'Answer',
          'text': '1. Open Instagram app or website and copy the URL link of the Video, Reel, or Story you want to download. 2. Paste the URL into the input field on SnapSave. 3. Click the "Download" button and select your preferred quality (1080p, 720p, or MP3 audio).',
        },
      },
      {
        '@type': 'Question',
        'name': 'Do I need to sign in or log into my Instagram account?',
        'acceptedAnswer': {
          '@type': 'Answer',
          'text': 'No! You do not need an account, password, or login credentials. SnapSave is completely free and anonymous.',
        },
      },
      {
        '@type': 'Question',
        'name': 'Can I download Instagram Stories anonymously?',
        'acceptedAnswer': {
          '@type': 'Answer',
          'text': 'Yes, SnapSave allows you to view and download public Instagram stories and highlights without leaving any trace or notifying the owner.',
        },
      },
    ],
  };

  const howToSchema = {
    '@context': 'https://schema.org',
    '@type': 'HowTo',
    'name': 'How to Download Instagram Videos & Reels with SnapSave',
    'description': 'Easy step-by-step guide to saving high quality Instagram media files instantly.',
    'step': [
      {
        '@type': 'HowToStep',
        'name': 'Copy Instagram URL',
        'text': 'Open the Instagram app or website, tap the share button on any video or photo, and select "Copy Link".',
      },
      {
        '@type': 'HowToStep',
        'name': 'Paste Link in SnapSave',
        'text': 'Paste the copied URL into the search box at SnapSave.app and click the Download button.',
      },
      {
        '@type': 'HowToStep',
        'name': 'Save to Device',
        'text': 'Choose your preferred media resolution (1080p Full HD, 4K, or MP3) and click Download to save the file immediately.',
      },
    ],
  };

  return (
    <>
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: JSON.stringify(webAppSchema) }}
      />
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: JSON.stringify(faqSchema) }}
      />
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: JSON.stringify(howToSchema) }}
      />
    </>
  );
}
