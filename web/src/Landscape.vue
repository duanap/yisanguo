<template>
  <svg
    class="art"
    viewBox="0 0 1440 850"
    preserveAspectRatio="xMidYMid slice"
    aria-hidden="true"
  >
    <defs>
      <linearGradient id="wash" x2="0" y2="1">
        <stop stop-color="#7e9991" />
        <stop offset="1" stop-color="#f4efdf" />
      </linearGradient>
      <linearGradient id="hill" x2="0" y2=".96">
        <stop stop-color="#254f4c" />
        <stop offset="1" stop-color="#aac0b4" />
      </linearGradient>
      <filter id="edge">
        <feTurbulence
          baseFrequency=".012 .045"
          numOctaves="4"
          seed="7"
          result="noise"
        />
        <feDisplacementMap in="SourceGraphic" in2="noise" scale="23" />
      </filter>
      <g id="tower" fill="#21413c">
        <path d="M-14 0V-68H14V0Z M-2 -63V-88H2V-63Z" />
        <path
          v-for="n in 4"
          :key="n"
          :transform="
            'translate(0 ' + (-n * 16 + 8) + ') scale(' + (1.1 - n * 0.11) + ')'
          "
          d="M-36 0 Q-22 3 0 -17 Q22 3 36 0 L25 6H-25Z"
        />
        <path
          stroke="#d9bd88"
          stroke-width="3"
          stroke-dasharray="4 12"
          d="M-6 -4V-64M4 -4V-64"
        />
      </g>
    </defs>
    <circle cx="508" cy="337" r="149" fill="#c95137" opacity=".89" />
    <g filter="url(#edge)">
      <path
        fill="url(#wash)"
        opacity=".56"
        d="M-10 390L112 345 180 388 254 361 361 451 427 425 467 432 531 387 550 391 619 330 651 358 707 309 798 404 910 357 1040 450 1330 260 1460 296V630H-10Z"
      />
      <path
        fill="url(#wash)"
        d="M-30 280L62 315 138 405 201 387 255 467 318 491 379 465 418 467 490 525 559 509 756 405 824 452 857 432 1061 546 1231 392 1326 411 1448 324V640H-30Z"
      />
      <path
        fill="url(#hill)"
        d="M-15 395L70 427 120 494 173 462 245 514 356 569 417 589 571 628 621 661H-12Z"
      />
      <path
        fill="url(#hill)"
        d="M549 718L749 616 871 615 1181 535 1449 422V766Z"
      />
    </g>
    <g fill="none" stroke="#345450" stroke-width="3">
      <path
        v-for="(k, i) in [0, 1, 2, 3, 4]"
        :key="k"
        :transform="
          'translate(' +
          (578 + i * 30) +
          ' ' +
          (223 + Math.sin(i * 1.3) * 17 - i * 7) +
          ') scale(' +
          (1 - i * 0.1) +
          ')'
        "
        d="M-16 -7Q-6 -8 0 0Q8 -11 17 -10"
      />
    </g>
    <path
      fill="#21413c"
      d="M-10 586L118 620 178 655 235 665 292 701 401 723 569 811 655 856H-10Z"
    />
    <use href="#tower" transform="translate(208 681) scale(1.45)" />
    <g fill="#21413c">
      <path
        v-for="i in 58"
        :key="i"
        :transform="
          'translate(' +
          i * 8 +
          ' ' +
          (578 + i * 3.1 + 8 * Math.sin(i)) +
          ') scale(' +
          (0.7 + Math.cos(i * 32) * 0.4) +
          ')'
        "
        d="M0 20V-48L-10 -14H-5L-17 6H-7L-19 25H19L7 6H17L5 -14H10L0 -48Z"
      />
    </g>
    <path
      d="M481 711Q511 725 551 711Q532 731 501 720Z M512 710V665L535 707Z"
      fill="#375b54"
    />
    <path
      d="M414 731h159m-83 9h123m42-40h91m-68-16h113m-263 67h27"
      stroke="#7a9991"
      opacity=".6"
      stroke-width="2"
    />
  </svg>
</template>
