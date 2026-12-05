import { useId, useState, type FormEvent } from 'react';
import { api } from '../api/client';
import { useApp } from '../app/AppContext';
import { ErrorNotice } from '../components/ErrorNotice';
import { Loading } from '../components/Loading';
import { StatusChip } from '../components/StatusChip';
import { useI18n } from '../i18n';
import { links } from '../lib/router';
import { useAction } from '../lib/useAction';
import { useOutline } from '../lib/useOutline';
import { usePageTitle } from '../lib/usePageTitle';

/**
 * Learning outside the role: every topic of type personal, grouped by
 * section in section and topic order (the counterpart of the role path), and
 * a form to add one without leaving the page.
 */
export function PersonalPage() {
  const { t } = useI18n();
  const { readOnly, bump } = useApp();
  usePageTitle(t('personal.title'));
  const res = useOutline();
  const add = useAction();
  const ids = { title: useId(), section: useId() };
  const [title, setTitle] = useState('');
  const [chosen, setChosen] = useState('');

  const outline = res.data ?? [];
  const groups = outline
    .map((o) => ({ section: o.section, topics: o.topics.filter((x) => x.type === 'personal') }))
    .filter((g) => g.topics.length > 0);
  const total = groups.reduce((n, g) => n + g.topics.length, 0);
  const mastered = groups.reduce((n, g) => n + g.topics.filter((x) => x.status === 'mastered').length, 0);
  // The chosen section, or the first one while nothing was picked (or it was deleted).
  const section = outline.some((o) => o.section.slug === chosen) ? chosen : (outline[0]?.section.slug ?? '');

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!section) return;
    if (await add.run(() => api.addTopic(section, { title, type: 'personal', status: 'pending' }))) {
      setTitle('');
      bump();
    }
  };

  return (
    <div className="page">
      <h1>{t('personal.title')}</h1>
      <p className="muted">{t('personal.intro')}</p>
      <ErrorNotice error={res.error} onRetry={res.reload} />
      {res.loading && !res.data ? <Loading /> : null}
      {res.data && total === 0 ? <p>{t('personal.empty')}</p> : null}
      {total > 0 ? <p className="big-number">{t('personal.summary', { mastered, total })}</p> : null}
      {groups.map((g) => (
        <section key={g.section.slug} aria-labelledby={`personal-${g.section.slug}`}>
          <h2 id={`personal-${g.section.slug}`}>
            <a href={links.section(g.section.slug)}>{g.section.title}</a>
          </h2>
          <ul className="plain stack">
            {g.topics.map((x) => (
              <li key={x.ref} className="card topic-row">
                <h3>
                  <a href={links.topic(x.ref)}>{x.title}</a>
                </h3>
                <p className="meta">
                  <StatusChip status={x.status} />
                  {x.suggested ? <span className="tag tag-accent">{t('section.suggestedBadge')}</span> : null}
                </p>
              </li>
            ))}
          </ul>
        </section>
      ))}

      {!readOnly && res.data ? (
        <section className="card" aria-labelledby={ids.title + '-h'}>
          <h2 id={ids.title + '-h'}>{t('personal.addTitle')}</h2>
          {outline.length === 0 ? (
            <p>
              {t('personal.noSections')} <a href={links.sections()}>{t('nav.sections')}</a>
            </p>
          ) : (
            <form onSubmit={(e) => void submit(e)} className="form">
              <div className="field">
                <label htmlFor={ids.title}>{t('personal.topicLabel')}</label>
                <input id={ids.title} value={title} required maxLength={160} onChange={(e) => setTitle(e.target.value)} />
              </div>
              <div className="field">
                <label htmlFor={ids.section}>{t('personal.sectionLabel')}</label>
                <select id={ids.section} value={section} onChange={(e) => setChosen(e.target.value)}>
                  {outline.map((o) => (
                    <option key={o.section.slug} value={o.section.slug}>
                      {o.section.title}
                    </option>
                  ))}
                </select>
                <p className="hint">{t('type.personalHint')}</p>
              </div>
              <ErrorNotice error={add.error} />
              <div className="actions actions-start">
                <button type="submit" className="btn btn-primary" disabled={add.busy || title.trim() === ''}>
                  {add.busy ? t('common.saving') : t('personal.add')}
                </button>
              </div>
            </form>
          )}
        </section>
      ) : null}
    </div>
  );
}
