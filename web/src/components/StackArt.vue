<template>
  <svg viewBox="0 0 460 310" fill="none" aria-hidden="true" class="stack-art">
    <defs>
      <linearGradient id="plate" x1="0" y1="0" x2=".85" y2="1">
        <stop stop-color="#fff"/><stop offset="1" stop-color="#96C6FF"/>
      </linearGradient>
      <linearGradient id="edge">
        <stop stop-color="#68DEFF"/><stop offset=".5" stop-color="#55B2FF"/><stop offset=".51" stop-color="#3388F4"/><stop offset="1" stop-color="#91B7FF"/>
      </linearGradient>
      <pattern id="iso" width="80" height="40" patternUnits="userSpaceOnUse">
        <path d="M0 0 80 40M0 40 80 0" stroke="#DBEAFE" opacity=".16" stroke-width=".8"/>
      </pattern>
      <g id="slab">
        <path d="M-104 0V13Q-104 17-98 20L-10 65Q0 70 10 65L98 20Q104 17 104 13V0" fill="url(#edge)"/>
        <path d="M-98 -7 -12 -51Q0 -57 12 -51L98 -7Q110 0 98 7L12 51Q0 57-12 51L-98 7Q-110 0-98-7Z" fill="url(#plate)" stroke="white"/>
      </g>
      <g id="cube">
        <path d="M-22 0 0-11 22 0 0 11Z" fill="#DFEEFF"/>
        <path d="M-22 0 0 11V36L-22 25Z" fill="#83CCFF"/>
        <path d="M22 0 0 11V36L22 25Z" fill="#5197FF"/>
      </g>
    </defs>
    <path fill="url(#iso)" d="M0 0H460V310H0Z"/>
    <g stroke="#B2E7FF" stroke-width="1.4">
      <path d="M0 220 104 168 180 206M288 210 360 246 460 196M210 135 94 77 0 124M254 184 420 101 460 121"/>
      <path d="M70 310 170 260 124 237 220 189M415 310 280 242 304 230" stroke-dasharray="5 5"/>
    </g>
    <g fill="#E2F9FF"><circle cx="104" cy="168" r="4"/><circle cx="360" cy="246" r="4"/><circle cx="420" cy="101" r="4"/><circle cx="124" cy="237" r="4"/></g>
    <use href="#cube" x="94" y="48"/>
    <use href="#cube" transform="translate(65 165) scale(.7)"/>
    <use href="#cube" transform="translate(384 88) scale(1.2)"/>
    <use href="#cube" transform="translate(402 197) scale(.7)"/>
    <g transform="translate(230 93)">
      <use href="#slab" y="106" opacity=".48"/>
      <use href="#slab" y="66" opacity=".75"/>
      <use href="#slab" y="26"/>
      <g transform="translate(0 24) scale(1 .53) rotate(45)">
        <rect x="-34" y="-34" width="68" height="68" rx="14" fill="#3565E8"/>
        <path transform="rotate(-45)" d="M-17 0 -5 12 17-12" stroke="white" stroke-linecap="round" stroke-linejoin="round" stroke-width="8"/>
      </g>
    </g>
  </svg>
</template>
