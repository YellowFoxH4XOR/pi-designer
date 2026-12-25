import { Icon } from './Icon';
import { RichText } from './RichText';
import { parseAssistantText, type ParsedFormAnswers } from './protocol';

/** A reply saved by the chat πDesigner used to have. Agents now answer in their terminal. */
export function AgentMessage({ text, answered }: { text: string; answered?: Map<string, ParsedFormAnswers> }) {
  const parsed = parseAssistantText(text);
  return <div class="agent-message">
    {parsed.narration && <details class="design-notes">
      <summary><Icon name="eye" size={14}/>Design notes</summary>
      <div class="design-notes-body"><RichText text={parsed.narration}/></div>
    </details>}
    {parsed.answer && <RichText text={parsed.answer}/>}
    {parsed.forms.filter((form) => !form.invalid).map((form) => {
      const entries = answered?.get(form.id)?.entries;
      return <details class={`form-collapsed ${entries ? 'form-answered' : 'form-unanswered'}`} key={form.id}>
        <summary><Icon name={entries ? 'check' : 'skills'} size={14}/>{form.title || 'Questions'}<span>{entries ? 'Answered' : 'Unanswered'}</span></summary>
        {entries
          ? entries.length ? <dl class="form-answer-list">{entries.map((entry, index) => <div key={index}><dt>{entry.label}</dt><dd>{entry.display}</dd></div>)}</dl> : <p class="form-answer-empty">Skipped.</p>
          : <ul class="form-question-list">{form.questions.map((question) => <li key={question.id}>{question.label}</li>)}</ul>}
      </details>;
    })}
  </div>;
}
