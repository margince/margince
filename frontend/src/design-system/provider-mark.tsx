import { type CSSProperties, useId } from "react";
import { KeyRound } from "./icons";
import "./provider-mark.css";

/*
 * SANCTIONED LITERALS — third-party brand marks.
 *
 * Google's, Microsoft's and LinkedIn's own colours, identifying their sign-in
 * (or connect) providers. These are not design-system colours and must not be
 * tokenised: a provider mark rendered in Ledger Green is a wrong mark, and
 * re-tinting another company's logo is not ours to do. This file is the ONE
 * named exclusion in both colour gates, `scripts/check-ds-purity.sh` and the
 * colour check in `census/rules/conformance.census.ts`, each carrying that
 * reason.
 *
 * The icon set holds no brand logos, so the marks are inline SVG. They live in the
 * design system rather than in the auth screen because the mailbox-connect step
 * needs the same two (Google, Microsoft) and the network-connect step needs
 * LinkedIn: a second copy of any of these palettes is a second place for the
 * rule above to quietly stop holding.
 *
 * Webflow's and Typeform's marks come from the CC0 sets Simple Icons and SVG
 * Logos. The WhatsApp and Telegram marks are Simple Icons 16.40.0 (CC0), one
 * ink. Zalo's is our own drawing of its app tile, a bubble with a Z. Its
 * wordmark reads as a word, not an icon, at 16px. In a ProviderRow's tile the
 * three take their brand colours (`CHAT_BRAND`), since there the mark names
 * the account rather than sitting beside a number.
 *
 * Dispact's mark is its own app icon, traced from the logo Dispact supplied:
 * the orange tile with the cream D and speech bubble.
 *
 * The mark is chosen from the provider's `key`, the only part of a provider
 * this frontend decides. The button's label is the installation's own string,
 * served by `/auth/capabilities`. See `ProviderButtons` in
 * `features/sign-in/auth-providers.tsx`.
 */

/**
 * The brand word for a key this frontend recognises, or null.
 *
 * Same knowledge as the mark, so it lives beside it: recognising `google` well
 * enough to draw its logo is recognising it well enough to name it. A narrow
 * layout can then show "Google" where the installation's full label
 * ("Continue with Google") does not fit on one line.
 *
 * Two things this deliberately is NOT. It is not a translation — these are proper
 * nouns and stay identical in every locale, the same rule the served label
 * follows (§11.5). And it is not derived from the label by trimming a leading
 * "Continue with": the next installation's label is "Sign in with Okta" or a
 * German sentence, and a trim would mangle both. An unrecognised key returns
 * null, and the caller shows the server's own words — which are the only thing
 * that can be right for a provider this file has never heard of.
 */
export function providerBrandName(providerKey: string): string | null {
  if (providerKey === "google") {
    return "Google";
  }
  if (providerKey === "microsoft") {
    return "Microsoft";
  }
  if (providerKey === "dispact") return "Dispact";
  if (providerKey === "slack") return "Slack";
  if (providerKey === "teams") return "Teams";
  if (providerKey === "surfe") {
    return "Surfe";
  }
  return null;
}

// The AI tools a reader connects, by the same rule as the sign-in marks above.
// Paths come from the CC0 sets Simple Icons and SVG Logos, flattened to solid
// fills. A one-colour brand mark takes the text colour, so it holds in dark mode.
const AI_MARKS: Readonly<
  Record<
    string,
    Readonly<{ viewBox: string; paths: readonly (readonly [string, string])[] }>
  >
> = {
  claude: {
    viewBox: "0 0 24 24",
    paths: [
      [
        "#D97757",
        "m4.7144 15.9555 4.7174-2.6471.079-.2307-.079-.1275h-.2307l-.7893-.0486-2.6956-.0729-2.3375-.0971-2.2646-.1214-.5707-.1215-.5343-.7042.0546-.3522.4797-.3218.686.0608 1.5179.1032 2.2767.1578 1.6514.0972 2.4468.255h.3886l.0546-.1579-.1336-.0971-.1032-.0972L6.973 9.8356l-2.55-1.6879-1.3356-.9714-.7225-.4918-.3643-.4614-.1578-1.0078.6557-.7225.8803.0607.2246.0607.8925.686 1.9064 1.4754 2.4893 1.8336.3643.3035.1457-.1032.0182-.0728-.164-.2733-1.3539-2.4467-1.445-2.4893-.6435-1.032-.17-.6194c-.0607-.255-.1032-.4674-.1032-.7285L6.287.1335 6.6997 0l.9957.1336.419.3642.6192 1.4147 1.0018 2.2282 1.5543 3.0296.4553.8985.2429.8318.091.255h.1579v-.1457l.1275-1.706.2368-2.0947.2307-2.6957.0789-.7589.3764-.9107.7468-.4918.5828.2793.4797.686-.0668.4433-.2853 1.8517-.5586 2.9021-.3643 1.9429h.2125l.2429-.2429.9835-1.3053 1.6514-2.0643.7286-.8196.85-.9046.5464-.4311h1.0321l.759 1.1293-.34 1.1657-1.0625 1.3478-.8804 1.1414-1.2628 1.7-.7893 1.36.0729.1093.1882-.0183 2.8535-.607 1.5421-.2794 1.8396-.3157.8318.3886.091.3946-.3278.8075-1.967.4857-2.3072.4614-3.4364.8136-.0425.0304.0486.0607 1.5482.1457.6618.0364h1.621l3.0175.2247.7892.522.4736.6376-.079.4857-1.2142.6193-1.6393-.3886-3.825-.9107-1.3113-.3279h-.1822v.1093l1.0929 1.0686 2.0035 1.8092 2.5075 2.3314.1275.5768-.3218.4554-.34-.0486-2.2039-1.6575-.85-.7468-1.9246-1.621h-.1275v.17l.4432.6496 2.3436 3.5214.1214 1.0807-.17.3521-.6071.2125-.6679-.1214-1.3721-1.9246L14.38 17.959l-1.1414-1.9428-.1397.079-.674 7.2552-.3156.3703-.7286.2793-.6071-.4614-.3218-.7468.3218-1.4753.3886-1.9246.3157-1.53.2853-1.9004.17-.6314-.0121-.0425-.1397.0182-1.4328 1.9672-2.1796 2.9446-1.7243 1.8456-.4128.164-.7164-.3704.0667-.6618.4008-.5889 2.386-3.0357 1.4389-1.882.929-1.0868-.0062-.1579h-.0546l-6.3385 4.1164-1.1293.1457-.4857-.4554.0608-.7467.2307-.2429 1.9064-1.3114Z",
      ],
    ],
  },
  openai: {
    viewBox: "0 0 256 260",
    paths: [
      [
        "currentColor",
        "M239.183914,106.202783 C245.054304,88.5242096 243.02228,69.1733805 233.607599,53.0998864 C219.451678,28.4588021 190.999703,15.7836129 163.213007,21.739505 C147.554077,4.32145883 123.794909,-3.42398554 100.87901,1.41873898 C77.9631105,6.26146349 59.3690093,22.9572536 52.0959621,45.2214219 C33.8436494,48.9644867 18.0901721,60.392749 8.86672513,76.5818033 C-5.443491,101.182962 -2.19544431,132.215255 16.8986662,153.320094 C11.0060865,170.990656 13.0197283,190.343991 22.4238231,206.422991 C36.5975553,231.072344 65.0680342,243.746566 92.8695738,237.783372 C105.235639,251.708249 123.001113,259.630942 141.623968,259.52692 C170.105359,259.552169 195.337611,241.165718 204.037777,214.045661 C222.28734,210.296356 238.038489,198.869783 247.267014,182.68528 C261.404453,158.127515 258.142494,127.262775 239.183914,106.202783 L239.183914,106.202783 Z M141.623968,242.541207 C130.255682,242.559177 119.243876,238.574642 110.519381,231.286197 L112.054146,230.416496 L163.724595,200.590881 C166.340648,199.056444 167.954321,196.256818 167.970781,193.224005 L167.970781,120.373788 L189.815614,133.010026 C190.034132,133.121423 190.186235,133.330564 190.224885,133.572774 L190.224885,193.940229 C190.168603,220.758427 168.442166,242.484864 141.623968,242.541207 Z M37.1575749,197.93062 C31.456498,188.086359 29.4094818,176.546984 31.3766237,165.342426 L32.9113895,166.263285 L84.6329973,196.088901 C87.2389349,197.618207 90.4682717,197.618207 93.0742093,196.088901 L156.255402,159.663793 L156.255402,184.885111 C156.243557,185.149771 156.111725,185.394602 155.89729,185.550176 L103.561776,215.733903 C80.3054953,229.131632 50.5924954,221.165435 37.1575749,197.93062 Z M23.5493181,85.3811273 C29.2899861,75.4733097 38.3511911,67.9162648 49.1287482,64.0478825 L49.1287482,125.438515 C49.0891492,128.459425 50.6965386,131.262556 53.3237748,132.754232 L116.198014,169.025864 L94.3531808,181.662102 C94.1132325,181.789434 93.8257461,181.789434 93.5857979,181.662102 L41.3526015,151.529534 C18.1419426,138.076098 10.1817681,108.385562 23.5493181,85.125333 L23.5493181,85.3811273 Z M203.0146,127.075598 L139.935725,90.4458545 L161.7294,77.8607748 C161.969348,77.7334434 162.256834,77.7334434 162.496783,77.8607748 L214.729979,108.044502 C231.032329,117.451747 240.437294,135.426109 238.871504,154.182739 C237.305714,172.939368 225.050719,189.105572 207.414262,195.67963 L207.414262,134.288998 C207.322521,131.276867 205.650697,128.535853 203.0146,127.075598 Z M224.757116,94.3850867 L223.22235,93.4642272 L171.60306,63.3828173 C168.981293,61.8443751 165.732456,61.8443751 163.110689,63.3828173 L99.9806554,99.8079259 L99.9806554,74.5866077 C99.9533004,74.3254088 100.071095,74.0701869 100.287609,73.9215426 L152.520805,43.7889738 C168.863098,34.3743518 189.174256,35.2529043 204.642579,46.0434841 C220.110903,56.8340638 227.949269,75.5923959 224.757116,94.1804513 L224.757116,94.3850867 Z M88.0606409,139.097931 L66.2158076,126.512851 C65.9950399,126.379091 65.8450965,126.154176 65.8065367,125.898945 L65.8065367,65.684966 C65.8314495,46.8285367 76.7500605,29.6846032 93.8270852,21.6883055 C110.90411,13.6920079 131.063833,16.2835462 145.5632,28.338998 L144.028434,29.2086986 L92.3579852,59.0343142 C89.7419327,60.5687513 88.1282597,63.3683767 88.1117998,66.4011901 L88.0606409,139.097931 Z M99.9294965,113.5185 L128.06687,97.3011417 L156.255402,113.5185 L156.255402,145.953218 L128.169187,162.170577 L99.9806554,145.953218 L99.9294965,113.5185 Z",
      ],
    ],
  },
  "github-copilot": {
    viewBox: "0 0 24 24",
    paths: [
      [
        "currentColor",
        "M23.922 16.997C23.061 18.492 18.063 22.02 12 22.02 5.937 22.02.939 18.492.078 16.997A.641.641 0 0 1 0 16.741v-2.869a.883.883 0 0 1 .053-.22c.372-.935 1.347-2.292 2.605-2.656.167-.429.414-1.055.644-1.517a10.098 10.098 0 0 1-.052-1.086c0-1.331.282-2.499 1.132-3.368.397-.406.89-.717 1.474-.952C7.255 2.937 9.248 1.98 11.978 1.98c2.731 0 4.767.957 6.166 2.093.584.235 1.077.546 1.474.952.85.869 1.132 2.037 1.132 3.368 0 .368-.014.733-.052 1.086.23.462.477 1.088.644 1.517 1.258.364 2.233 1.721 2.605 2.656a.841.841 0 0 1 .053.22v2.869a.641.641 0 0 1-.078.256Zm-11.75-5.992h-.344a4.359 4.359 0 0 1-.355.508c-.77.947-1.918 1.492-3.508 1.492-1.725 0-2.989-.359-3.782-1.259a2.137 2.137 0 0 1-.085-.104L4 11.746v6.585c1.435.779 4.514 2.179 8 2.179 3.486 0 6.565-1.4 8-2.179v-6.585l-.098-.104s-.033.045-.085.104c-.793.9-2.057 1.259-3.782 1.259-1.59 0-2.738-.545-3.508-1.492a4.359 4.359 0 0 1-.355-.508Zm2.328 3.25c.549 0 1 .451 1 1v2c0 .549-.451 1-1 1-.549 0-1-.451-1-1v-2c0-.549.451-1 1-1Zm-5 0c.549 0 1 .451 1 1v2c0 .549-.451 1-1 1-.549 0-1-.451-1-1v-2c0-.549.451-1 1-1Zm3.313-6.185c.136 1.057.403 1.913.878 2.497.442.544 1.134.938 2.344.938 1.573 0 2.292-.337 2.657-.751.384-.435.558-1.15.558-2.361 0-1.14-.243-1.847-.705-2.319-.477-.488-1.319-.862-2.824-1.025-1.487-.161-2.192.138-2.533.529-.269.307-.437.808-.438 1.578v.021c0 .265.021.562.063.893Zm-1.626 0c.042-.331.063-.628.063-.894v-.02c-.001-.77-.169-1.271-.438-1.578-.341-.391-1.046-.69-2.533-.529-1.505.163-2.347.537-2.824 1.025-.462.472-.705 1.179-.705 2.319 0 1.211.175 1.926.558 2.361.365.414 1.084.751 2.657.751 1.21 0 1.902-.394 2.344-.938.475-.584.742-1.44.878-2.497Z",
      ],
    ],
  },
  gemini: {
    viewBox: "0 0 24 24",
    paths: [
      [
        "#8E75B2",
        "M11.04 19.32Q12 21.51 12 24q0-2.49.93-4.68.96-2.19 2.58-3.81t3.81-2.55Q21.51 12 24 12q-2.49 0-4.68-.93a12.3 12.3 0 0 1-3.81-2.58 12.3 12.3 0 0 1-2.58-3.81Q12 2.49 12 0q0 2.49-.96 4.68-.93 2.19-2.55 3.81a12.3 12.3 0 0 1-3.81 2.58Q2.49 12 0 12q2.49 0 4.68.96 2.19.93 3.81 2.55t2.55 3.81",
      ],
    ],
  },
  cursor: {
    viewBox: "0 0 24 24",
    paths: [
      [
        "currentColor",
        "M11.503.131 1.891 5.678a.84.84 0 0 0-.42.726v11.188c0 .3.162.575.42.724l9.609 5.55a1 1 0 0 0 .998 0l9.61-5.55a.84.84 0 0 0 .42-.724V6.404a.84.84 0 0 0-.42-.726L12.497.131a1.01 1.01 0 0 0-.996 0M2.657 6.338h18.55c.263 0 .43.287.297.515L12.23 22.918c-.062.107-.229.064-.229-.06V12.335a.59.59 0 0 0-.295-.51l-9.11-5.257c-.109-.063-.064-.23.061-.23",
      ],
    ],
  },
  vscode: {
    viewBox: "0 0 256 254",
    paths: [
      [
        "#0065A9",
        "M246.134784,26.873337 L193.593025,1.57523773 C187.51178,-1.35300582 180.243173,-0.117807811 175.469819,4.65514684 L3.46641717,161.482221 C-1.16004072,165.700742 -1.1547215,172.984291 3.47789235,177.19584 L17.5276804,189.967949 C21.3150858,193.411497 27.0189053,193.664509 31.0966765,190.571591 L238.228667,33.4363005 C245.177523,28.1646927 255.158535,33.1209324 255.158535,41.8432608 L255.158535,41.2332436 C255.158535,35.11066 251.651235,29.5293619 246.134784,26.873337 Z",
      ],
      [
        "#007ACC",
        "M246.134784,226.816011 L193.593025,252.11419 C187.51178,255.041754 180.243173,253.806579 175.469819,249.034221 L3.46641717,92.2070273 C-1.16004072,87.9888047 -1.1547215,80.7049573 3.47789235,76.4935082 L17.5276804,63.7209012 C21.3150858,60.2778506 27.0189053,60.0243409 31.0966765,63.1179565 L238.228667,220.252649 C245.177523,225.524058 255.158535,220.568416 255.158535,211.84549 L255.158535,212.456104 C255.158535,218.57819 251.651235,224.159388 246.134784,226.816011 Z",
      ],
      [
        "#1F9CF0",
        "M193.428324,252.134497 C187.345086,255.060069 180.076479,253.823898 175.303125,249.050544 C181.184153,254.931571 191.240868,250.765843 191.240868,242.448334 L191.240868,11.2729623 C191.240868,2.95542269 181.184153,-1.21005093 175.303125,4.67135981 C180.076479,-0.102038107 187.345086,-1.3389793 193.428324,1.58667934 L245.961117,26.8500144 C251.481553,29.5046448 254.991841,35.0879351 254.991841,41.2132082 L254.991841,212.509283 C254.991841,218.634357 251.481553,224.217548 245.961117,226.872178 L193.428324,252.134497 Z",
      ],
    ],
  },
  "visual-studio": {
    viewBox: "0 0 256 256",
    paths: [
      [
        "#52218A",
        "M36.9866667,200.406215 C33.9280235,203.019746 29.6590738,203.689992 25.9466667,202.139549 L6.56,194.006215 C2.60661593,192.357112 0.0232284231,188.503034 0,184.219549 L0,70.4595487 C0.0232284231,66.1760633 2.60661593,62.3219852 6.56,60.6728821 L25.9466667,52.6728821 C29.6590738,51.122439 33.9280235,51.7926847 36.9866667,54.4062154 L41.3333333,58.0062154 C39.5360867,56.7141841 37.1664204,56.5381696 35.1980103,57.5504947 C33.2296003,58.5628199 31.9944221,60.5927545 32,62.8062154 L32,191.872882 C31.9944221,194.086343 33.2296003,196.116278 35.1980103,197.128603 C37.1664204,198.140928 39.5360867,197.964913 41.3333333,196.672882 L36.9866667,200.406215 Z",
      ],
      [
        "#6C33AF",
        "M6.56,194.006215 C2.60661593,192.357112 0.0232284231,188.503034 0,184.219549 L0,183.339549 C0.0268934047,185.858586 1.58492217,188.107394 3.9339112,189.017627 C6.28290023,189.927861 8.94941357,189.316063 10.6666667,187.472882 L176,4.67288206 C180.797767,-0.101060222 188.080373,-1.3397438 194.186667,1.57954873 L246.933333,26.9662154 C252.477775,29.6321062 256.002663,35.2408256 256,41.3928821 L256,42.0062154 C255.996628,38.1026642 253.745578,34.5500434 250.217325,32.8799659 C246.689073,31.2098885 242.514491,31.7209739 239.493333,34.1928821 L41.3333333,196.672882 L36.9866667,200.406215 C33.9280235,203.019746 29.6590738,203.689992 25.9466667,202.139549 L6.56,194.006215 Z",
      ],
      [
        "#854CC7",
        "M6.56,60.6728821 C2.60661593,62.3219852 0.0232284231,66.1760633 0,70.4595487 L0,71.3395487 C0.0268934047,68.8205111 1.58492217,66.5717033 3.9339112,65.6614701 C6.28290023,64.7512369 8.94941357,65.3630345 10.6666667,67.2062154 L176,250.006215 C180.797767,254.780158 188.080373,256.018841 194.186667,253.099549 L246.933333,227.712882 C252.477775,225.046991 256.002663,219.438272 256,213.286215 L256,212.672882 C255.996628,216.576433 253.745578,220.129054 250.217325,221.799132 C246.689073,223.469209 242.514491,222.958124 239.493333,220.486215 L41.3333333,58.0062154 L36.9866667,54.2728821 C33.9010187,51.7044121 29.634528,51.0860801 25.9466667,52.6728821 L6.56,60.6728821 Z",
      ],
      [
        "#B179F1",
        "M194.186667,253.099549 C188.080373,256.018841 180.797767,254.780158 176,250.006215 C178.687118,252.67399 182.713996,253.466025 186.211298,252.014645 C189.7086,250.563265 191.991405,247.152711 192,243.366215 L192,11.3662154 C192.012965,7.57001396 189.738069,4.13973417 186.235938,2.67467621 C182.733808,1.20961825 178.694002,1.99824786 176,4.67288206 C180.797767,-0.101060222 188.080373,-1.3397438 194.186667,1.57954873 L246.933333,26.9395487 C252.477775,29.6054395 256.002663,35.214159 256,41.3662154 L256,213.312882 C256.002663,219.464938 252.477775,225.073658 246.933333,227.739549 L194.186667,253.099549 Z",
      ],
    ],
  },
  jetbrains: {
    viewBox: "0 0 24 24",
    paths: [
      [
        "currentColor",
        "M2.345 23.997A2.347 2.347 0 0 1 0 21.652V10.988C0 9.665.535 8.37 1.473 7.433l5.965-5.961A5.01 5.01 0 0 1 10.989 0h10.666A2.347 2.347 0 0 1 24 2.345v10.664a5.056 5.056 0 0 1-1.473 3.554l-5.965 5.965A5.017 5.017 0 0 1 13.007 24v-.003H2.345Zm8.969-6.854H5.486v1.371h5.828v-1.371ZM3.963 6.514h13.523v13.519l4.257-4.257a3.936 3.936 0 0 0 1.146-2.767V2.345c0-.678-.552-1.234-1.234-1.234H10.989a3.897 3.897 0 0 0-2.767 1.145L3.963 6.514Zm-.192.192L2.256 8.22a3.944 3.944 0 0 0-1.145 2.768v10.664c0 .678.552 1.234 1.234 1.234h10.666a3.9 3.9 0 0 0 2.767-1.146l1.512-1.511H3.771V6.706Z",
      ],
    ],
  },
};

// The messengers a number or a chat handle opens, each one ink on the text
// colour. A row of three brand colours beside every number would outshout it.
const CHAT_MARKS: Readonly<Record<string, string>> = {
  whatsapp:
    "M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413Z",
  telegram:
    "M11.944 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.056 0zm4.962 7.224c.1-.002.321.023.465.14a.506.506 0 0 1 .171.325c.016.093.036.306.02.472-.18 1.898-.962 6.502-1.36 8.627-.168.9-.499 1.201-.82 1.23-.696.065-1.225-.46-1.9-.902-1.056-.693-1.653-1.124-2.678-1.8-1.185-.78-.417-1.21.258-1.91.177-.184 3.247-2.977 3.307-3.23.007-.032.014-.15-.056-.212s-.174-.041-.249-.024c-.106.024-1.793 1.14-5.061 3.345-.48.33-.913.49-1.302.48-.428-.008-1.252-.241-1.865-.44-.752-.245-1.349-.374-1.297-.789.027-.216.325-.437.893-.663 3.498-1.524 5.83-2.529 6.998-3.014 3.332-1.386 4.025-1.627 4.476-1.635z",
  // The bubble winds against the tile and the Z with it, so the default
  // nonzero fill cuts the bubble out and fills the Z again.
  zalo: "M7 2h10a5 5 0 0 1 5 5v10a5 5 0 0 1-5 5H7a5 5 0 0 1-5-5V7a5 5 0 0 1 5-5Zm2.5 3.5a5 5 0 0 0-2.65 9.24L5.8 18.3l4.5-2.8h4.2a5 5 0 0 0 0-10ZM8 7.4h8v1.8l-4.8 2.6H16v1.8H8v-1.8l4.8-2.6H8Z",
};

// The same three in their own colours, which a ProviderRow's tile uses.
const CHAT_BRAND: Readonly<Record<string, string>> = {
  whatsapp: "#25D366",
  telegram: "#26A5E4",
  zalo: "#0068FF",
};

const DISPACT_LETTERS =
  "M11.42 18.05C11.71 17.85 12.16 17.41 12.63 16.9L13.05 16.43 L14.65 16.4C16.46 16.37 16.65 16.34 17.34 15.98C19.11 15.06 19.97 12.44 19.33 9.88C18.88 8.07 17.72 6.86 16.22 6.61C15.79 6.54 13.3 6.55 13.15 6.62C12.98 6.69 13 6.84 13.2 7.03C13.65 7.47 13.84 7.92 13.85 8.62C13.86 9.25 13.83 9.23 14.85 9.23C15.41 9.23 15.66 9.25 15.78 9.3C16.17 9.47 16.63 10.15 16.8 10.8C17.1 11.99 16.78 13.01 15.92 13.58L15.59 13.8 L13.2 13.82C11.55 13.83 10.79 13.85 10.75 13.88C10.7 13.92 10.69 14.34 10.69 15.97C10.69 17.94 10.69 18 10.78 18.09C10.92 18.23 11.19 18.22 11.42 18.05ZM9.51 15.93C9.6 15.83 9.58 13.95 9.49 13.85C9.43 13.79 9.26 13.78 8.41 13.78C7.16 13.78 6.99 13.73 6.79 13.29C6.66 12.99 6.66 8.27 6.79 8.1C6.88 7.99 6.9 7.99 7.85 7.98C9.53 7.95 10.09 8.15 10.45 8.88L10.6 9.18 L10.62 10.48C10.64 11.63 10.65 11.8 10.72 11.85C10.83 11.93 12.75 11.93 12.83 11.85C12.88 11.81 12.89 11.47 12.89 10.61C12.89 9.47 12.89 9.41 12.77 9.04C12.23 7.32 11.06 6.14 9.6 5.84C9.3 5.78 8.87 5.77 7.09 5.77L4.94 5.77 L4.78 5.87C4.43 6.1 4.45 5.86 4.47 10.08C4.48 13.54 4.49 13.87 4.56 14.13C4.88 15.17 5.56 15.79 6.53 15.94C6.96 16 9.44 15.99 9.51 15.93Z";

// Each mark on a page needs its own gradient id. A shared one paints every
// tile with the first mark's, and a hidden first mark leaves the rest unfilled.
function DispactMark() {
  // React's ids carry punctuation an SVG url() reference may not survive.
  const gradient = `dispact${useId().replaceAll(/[^\w-]/g, "")}`;
  return (
    <svg
      className="provider-mark"
      viewBox="0 0 24 24"
      aria-hidden="true"
      focusable="false"
    >
      <defs>
        <linearGradient
          id={gradient}
          x1="0"
          y1="24"
          x2="24"
          y2="0"
          gradientUnits="userSpaceOnUse"
        >
          <stop offset="0" stopColor="#EC6604" />
          <stop offset="1" stopColor="#E8823B" />
        </linearGradient>
      </defs>
      <rect width="24" height="24" rx="5.5" fill={`url(#${gradient})`} />
      <path fill="#FBE3D2" d={DISPACT_LETTERS} />
    </svg>
  );
}

const LINKEDIN_LETTERS =
  "M7.12 9.4H4.4V19.4h2.72zm-1.36-4.36a1.58 1.58 0 1 0 0 3.16 1.58 1.58 0 0 0 0-3.16M19.6 19.4v-5.5c0-2.95-1.57-4.32-3.67-4.32a3.17 3.17 0 0 0-2.87 1.58V9.4H10.35c.03.72 0 10 0 10h2.71v-5.58c0-.3.02-.6.11-.81a1.79 1.79 0 0 1 1.63-1.2c1.15 0 1.6.87 1.6 2.16v5.43z";

/**
 * An unrecognised key still gets a mark.
 *
 * `AuthCapabilities.oidc_providers[].key` is an open string in the contract, so
 * a self-hosted installation can name a provider this frontend has never heard
 * of. Rendering nothing for it would hide a working sign-in path; a neutral key
 * icon says "a provider, not one I have a logo for", which is the honest answer.
 */
export function ProviderMark({
  providerKey,
  ink = false,
}: Readonly<{
  providerKey: string;
  /** LinkedIn drawn in the text colour, as a line glyph beside our own ones. */
  ink?: boolean;
}>) {
  if (providerKey === "dispact") {
    return <DispactMark />;
  }
  if (providerKey === "slack") {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
      >
        <path
          fill="#36C5F0"
          d="M5 10a2 2 0 1 1 2-2v2H5Zm5 0H8V3a2 2 0 1 1 4 0v5a2 2 0 0 1-2 2Z"
        />
        <path
          fill="#2EB67D"
          d="M14 5a2 2 0 1 1 2 2h-2V5Zm0 5V8h7a2 2 0 1 1 0 4h-5a2 2 0 0 1-2-2Z"
        />
        <path
          fill="#ECB22E"
          d="M19 14a2 2 0 1 1-2 2v-2h2Zm-5 0h2v7a2 2 0 1 1-4 0v-5a2 2 0 0 1 2-2Z"
        />
        <path
          fill="#E01E5A"
          d="M10 19a2 2 0 1 1-2-2h2v2Zm0-5v2H3a2 2 0 1 1 0-4h5a2 2 0 0 1 2 2Z"
        />
      </svg>
    );
  }
  if (providerKey === "teams") {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
      >
        <circle cx="17.5" cy="5" r="2.5" fill="#5059C9" />
        <circle cx="11" cy="4" r="3" fill="#7B83EB" />
        <path fill="#5059C9" d="M14 9h8v7a4 4 0 0 1-8 0Z" />
        <path fill="#7B83EB" d="M6 8h11v10a5.5 5.5 0 0 1-11 0Z" />
        <rect x="1" y="7" width="12" height="13" rx="1" fill="#4B53BC" />
        <path fill="#FFF" d="M4 10h6v2H8v6H6v-6H4Z" />
      </svg>
    );
  }
  if (providerKey === "google") {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
      >
        <path
          fill="#4285F4"
          d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.76h3.56c2.08-1.92 3.28-4.74 3.28-8.09Z"
        />
        <path
          fill="#34A853"
          d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.56-2.76c-.98.66-2.24 1.06-3.72 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84A11 11 0 0 0 12 23Z"
        />
        <path
          fill="#FBBC05"
          d="M5.84 14.11a6.6 6.6 0 0 1 0-4.22V7.05H2.18a11 11 0 0 0 0 9.9l3.66-2.84Z"
        />
        <path
          fill="#EA4335"
          d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1A11 11 0 0 0 2.18 7.05l3.66 2.84C6.71 7.31 9.14 5.38 12 5.38Z"
        />
      </svg>
    );
  }
  if (providerKey === "microsoft") {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
      >
        <path fill="#F25022" d="M2 2h9.5v9.5H2z" />
        <path fill="#7FBA00" d="M12.5 2H22v9.5h-9.5z" />
        <path fill="#00A4EF" d="M2 12.5h9.5V22H2z" />
        <path fill="#FFB900" d="M12.5 12.5H22V22h-9.5z" />
      </svg>
    );
  }
  if (providerKey === "linkedin" && ink) {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
      >
        {/* Scaled by 0.8333, the 2.4 stroke draws at a line icon's 2. */}
        <rect
          width="24"
          height="24"
          rx="4"
          fill="none"
          stroke="currentColor"
          strokeWidth="2.4"
          transform="translate(2.0004 2.0004) scale(0.8333)"
        />
        <path
          fill="currentColor"
          transform="translate(3 3) scale(0.75)"
          d={LINKEDIN_LETTERS}
        />
      </svg>
    );
  }
  if (providerKey === "linkedin") {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
      >
        {/* LinkedIn's own blue, not the design system's — the badge shape
            carries the fill, so it reads the same against either theme's
            page background rather than depending on currentColor. */}
        <rect width="24" height="24" rx="4" fill="#0A66C2" />
        <path fill="#fff" d={LINKEDIN_LETTERS} />
      </svg>
    );
  }
  if (providerKey === "webflow") {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
      >
        <path
          fill="#146EF5"
          d="m24 4.515-7.658 14.97H9.149l3.205-6.204h-.144C9.566 16.713 5.621 18.973 0 19.485v-6.118s3.596-.213 5.71-2.435H0V4.515h6.417v5.278l.144-.001 2.622-5.277h4.854v5.244h.144l2.72-5.244H24Z"
        />
      </svg>
    );
  }
  if (providerKey === "typeform") {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 256 257"
        aria-hidden="true"
        focusable="false"
      >
        {/* Typeform's mark is one ink, black on light and white on dark, so it
            takes the text colour rather than a literal that vanishes on the
            dark theme. */}
        <path
          fill="currentColor"
          d="M121.24.474c33.019-2.718 56.734 6.045 82.25 31.547c27.549 27.532 45.864 63.212 50.8 101.218c5.492 42.266-2.062 73.807-25.326 96.898c-22.247 22.08-54.74 29.364-98.146 25.735l-1.797-.158c-36.963-3.398-63.107-15.517-88.438-41.171C13.526 187.14-.732 156.026.029 123.37c.372-15.987 4.901-29.612 13.635-42.98c5.726-8.765 11.54-15.602 23.704-28.14l4.06-4.158l4.474-4.536C74.73 14.58 93.707 2.741 121.24.475m80.288 33.51C176.586 9.057 153.672.59 121.468 3.241c-27.14 2.234-45.78 14.091-74.95 43.635l-2.11 2.141c-14.21 14.448-20.87 21.835-26.738 30.378l-.854 1.26l-.828 1.252c-8.461 12.95-12.824 26.078-13.184 41.528c-.743 31.846 13.194 62.258 39.754 89.157c25.267 25.59 51.225 37.4 88.49 40.514l1.85.148c41.744 3.21 72.867-4.002 94.11-25.087c22.57-22.402 29.92-53.088 24.53-94.57c-4.855-37.382-22.884-72.503-50.01-99.613M166.984 93.39v13.56h-28.797v77.712h-14.345V106.95H95.045V93.39z"
        />
      </svg>
    );
  }
  if (providerKey === "surfe") {
    return (
      <svg
        className="provider-mark"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
      >
        {/* Surfe's own dark, on the same badge shape the others use.
            Deliberately their INITIAL rather than a redrawing of their logo:
            the marks above are each vendor's published logo geometry, and
            approximating one from memory would put a wrong mark in their
            colours — worse than a plain letter that claims to be nothing more
            than a letter. Replace it if Surfe publish usage terms and artwork. */}
        <rect width="24" height="24" rx="4" fill="#1A1A2E" />
        <text
          x="12"
          y="17"
          textAnchor="middle"
          fill="#fff"
          fontSize="14"
          /* The weight comes from the token, and it has to come through
             `style`: `font-weight` here is an SVG presentation ATTRIBUTE, and
             an attribute value is not a CSS value — a var() in one resolves to
             nothing and the letter renders at the default weight. The property
             does take it. `fontSize` stays an attribute on purpose: it is a
             length in this mark's own 24-unit viewBox, not document type. */
          style={{ fontWeight: "var(--fontWeightBold)" }}
          fontFamily="system-ui, sans-serif"
        >
          S
        </text>
      </svg>
    );
  }
  if (Object.hasOwn(CHAT_MARKS, providerKey)) {
    return (
      <svg
        className="provider-mark provider-mark-chat"
        viewBox="0 0 24 24"
        aria-hidden="true"
        focusable="false"
        style={
          { "--providerMarkBrand": CHAT_BRAND[providerKey] } as CSSProperties
        }
      >
        <path fill="currentColor" d={CHAT_MARKS[providerKey]} />
      </svg>
    );
  }
  // An own-key check: a custom provider named "constructor" keeps the fallback.
  const mark = Object.hasOwn(AI_MARKS, providerKey)
    ? AI_MARKS[providerKey]
    : undefined;
  if (mark) {
    return (
      <svg
        className="provider-mark"
        viewBox={mark.viewBox}
        aria-hidden="true"
        focusable="false"
      >
        {mark.paths.map(([fill, d]) => (
          <path key={d} fill={fill} d={d} />
        ))}
      </svg>
    );
  }
  return <KeyRound className="provider-mark" aria-hidden="true" />;
}
