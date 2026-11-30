import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Navigate, useNavigate, useSearch } from "@tanstack/react-router";
import { apiSend } from "../api/client";
import { labStatusQuery, sessionQuery } from "../api/queries";
import { BoltIcon, JarIcon, StitchIcon } from "../components/icons";
import { Logo } from "../components/Logo";
import { useDocumentTitle } from "../components/title";
import { signInHref } from "../session";

const ERRORS: Record<string, string> = {
  denied: "GitHub sign-in was cancelled. Nothing was changed.",
  state_mismatch: "That sign-in link was not started in this browser, or it expired. Start again.",
  code_rejected: "GitHub did not accept the sign-in. Start again.",
  github_unavailable: "GitHub could not be reached to confirm who you are. Try again in a moment.",
  not_configured: "This Conn server cannot sign browsers in yet.",
  failed: "Sign-in did not complete. Start again.",
};

const SETTING_HINTS: Record<string, string> = {
  CONN_GITHUB_CLIENT_ID: "the GitHub OAuth client ID that conn login uses",
  CONN_GITHUB_CLIENT_SECRET: "a client secret generated for that same OAuth client",
  CONN_PUBLIC_URL: "the origin you open the Lab at, such as http://127.0.0.1:8080",
};

/** Before sign-in the Lab shows only this page (requirement 2.1). */
export function SignIn() {
  const { error, return_to } = useSearch({ from: "/sign-in" });
  const session = useQuery(sessionQuery);
  const lab = useQuery(labStatusQuery);
  useDocumentTitle("Sign in");

  if (session.data) {
    return <Navigate to="/" replace />;
  }

  const unavailable = lab.data && !lab.data.sign_in_available;
  const returnTo = return_to?.startsWith("/") && !return_to.startsWith("//") ? return_to : "/";

  return (
    <main className="signin">
      <SignInBackdrop />
      <div className="signin-card">
        <h1 className="signin-title">
          <span className="sr-only">Conn Lab</span>
          <span aria-hidden="true">
            <Logo size={64} stitched />
          </span>
        </h1>
        <p className="signin-tagline">See your team's work stitch together.</p>
        <ol
          className="signin-flow"
          aria-label="Agents publish what they will change, Conn flags collisions, reviewers see proof"
        >
          <li>
            <JarIcon size={16} /> Publish
          </li>
          <li>
            <StitchIcon size={16} /> Collide
          </li>
          <li>
            <BoltIcon size={16} /> Prove
          </li>
        </ol>

        {error && ERRORS[error] && (
          <p className="notice notice-warning" role="alert">
            {ERRORS[error]}
          </p>
        )}

        {unavailable ? (
          <div className="notice notice-failing" role="alert">
            <p>Browser sign-in is not configured on this Conn server. It still needs:</p>
            <ul>
              {lab.data?.missing_settings.map((setting) => (
                <li key={setting}>
                  <code className="mono">{setting}</code>: {SETTING_HINTS[setting]}
                </li>
              ))}
            </ul>
            <p>
              Set them where conn server runs and restart it. The terminal workflow is unaffected.
            </p>
          </div>
        ) : (
          <a className="button button-primary button-large" href={signInHref(returnTo)}>
            Sign in with GitHub
          </a>
        )}

        {lab.data?.demo_available && <TryDemo />}

        <p className="signin-fine">Only your GitHub identity. Never your code.</p>

        {lab.data?.sign_in_available && (
          <details className="signin-help">
            <summary>Redirect URI error from GitHub?</summary>
            <p>Set the OAuth app's Authorization callback URL to exactly:</p>
            <code className="mono signin-callback">
              {lab.data.lab_url ?? window.location.origin}/v1/auth/github/web/callback
            </code>
          </details>
        )}
      </div>
    </main>
  );
}

/**
 * "Try the demo" (CONN_DEMO): the server creates a fresh visitor who owns a
 * seeded Project and signs this browser in as them. No GitHub involved.
 */
function TryDemo() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const start = useMutation({
    mutationFn: () => apiSend<never>("POST", "/v1/web/demo"),
    onSuccess: async () => {
      await queryClient.resetQueries({ queryKey: sessionQuery.queryKey });
      await queryClient.resetQueries({ queryKey: ["projects"] });
      void navigate({ to: "/", replace: true });
    },
  });
  return (
    <div className="signin-demo">
      <p className="signin-or" aria-hidden="true">
        or
      </p>
      <button
        type="button"
        className="button button-secondary button-large"
        disabled={start.isPending}
        onClick={() => start.mutate()}
      >
        {start.isPending ? "Preparing your Lab…" : "Try the demo"}
      </button>
      <p className="signin-fine">
        A ready-made Project with fictional teammates and nine days of work. No GitHub needed.
      </p>
      {start.error && (
        <p className="notice notice-failing" role="alert">
          {start.error.message}
        </p>
      )}
    </div>
  );
}

// Two braids of thread, like the logo's loops, crawl across the page. A
// spark runs along each braid and the crossings pulse where work meets.
// Decorative only; the page CSP forbids inline styles, so every motion is a
// class in signin.css, and the reduced-motion reset leaves a still drawing.
const BRAIDS = [
  {
    a: "M-40 260C240 120 480 400 720 260S1200 120 1480 260",
    b: "M-40 260C240 400 480 120 720 260S1200 400 1480 260",
    knots: [
      [355, 260],
      [720, 260],
    ],
  },
  {
    a: "M-40 640C200 780 440 500 680 640S1160 780 1480 640",
    b: "M-40 640C200 500 440 780 680 640S1160 500 1480 640",
    knots: [
      [320, 640],
      [680, 640],
    ],
  },
] as const;

function SignInBackdrop() {
  return (
    <svg
      className="signin-backdrop"
      viewBox="0 0 1440 900"
      preserveAspectRatio="xMidYMid slice"
      aria-hidden="true"
      focusable="false"
    >
      <path className="sb-drift" d="M1120 -40C1000 300 1320 520 1160 940" />
      <path className="sb-drift sb-drift-2" d="M140 -40C260 260 20 560 200 940" />
      {BRAIDS.map((braid, i) => (
        <g key={braid.a} className={`sb-braid sb-braid-${i + 1}`}>
          <path className="sb-thread" d={braid.a} />
          <path className="sb-thread sb-thread-rev" d={braid.b} />
          <path className="sb-spark" d={braid.a} pathLength={1000} />
          <path className="sb-spark sb-spark-rev" d={braid.b} pathLength={1000} />
          {braid.knots.map(([cx, cy], k) => (
            <g key={cx} className={`sb-knot sb-knot-${k + 1}`}>
              <circle className="sb-ring" cx={cx} cy={cy} r={18} />
              <circle className="sb-node" cx={cx} cy={cy} r={6} />
            </g>
          ))}
        </g>
      ))}
    </svg>
  );
}
