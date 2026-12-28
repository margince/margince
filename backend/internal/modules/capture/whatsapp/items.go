// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp

import (
	"encoding/json"
	"fmt"
	"time"
)

// Item is one message, echo or delivery status of a webhook POST, cut out as a
// webhook body of its own. Decode reads Body again to the one event it holds, so
// a stored item needs no second decoder.
type Item struct {
	// PhoneNumberID is the business number the item belongs to, which decides the
	// connection it is stored under.
	PhoneNumberID string
	OccurredAt    time.Time
	// Key is the provider's redelivery key for the item. The same item sent again
	// has the same Key. A status for another state of one message does not.
	Key string
	// Identities name the customer by CustomerIdentities, or hold a status's
	// recipient. It is empty when the item names no customer.
	Identities []Identity
	// WABAID is the WhatsApp Business Account the entry names.
	WABAID string
	// Status is true for a delivery status, which is no message and files nothing.
	Status bool
	// Body is a whatsapp_business_account payload holding this item and nothing
	// else. Of the batch's contacts it keeps only the customer's own entry.
	Body []byte
}

// maxRepeatedBytes bounds what every item of a change carries a copy of: the
// entry's account id and the change's metadata. Without it a delivery costs its
// item count times their size.
const maxRepeatedBytes = 4 << 10

// Named is a business number and account that a delivery speaks of.
type Named struct{ PhoneNumberID, WABAID string }

// namedPayload reads no more of a delivery than the numbers it names. The item
// lists hold empty structs, so their length costs no memory.
type namedPayload struct {
	Object string `json:"object"`
	Entry  []struct {
		ID      string `json:"id"`
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				Metadata      wireMetadata `json:"metadata"`
				Messages      []struct{}   `json:"messages"`
				MessageEchoes []struct{}   `json:"message_echoes"`
				Statuses      []struct{}   `json:"statuses"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// NamedNumbers lists each number that a body's items name, once. It is what an
// unverified body may be read for. A body that is no payload names nothing.
func NamedNumbers(body []byte) []Named {
	var payload namedPayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.Object != objectWABA {
		return nil
	}
	var out []Named
	seen := map[Named]bool{}
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			value := change.Value
			if change.Field != fieldMessages && change.Field != fieldEchoes {
				continue
			}
			if len(value.Messages)+len(value.MessageEchoes)+len(value.Statuses) == 0 {
				continue
			}
			name := Named{PhoneNumberID: value.Metadata.PhoneNumberID, WABAID: entry.ID}
			if len(name.PhoneNumberID) > maxRepeatedBytes || len(name.WABAID) > maxRepeatedBytes || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// Split is what Items cut out of one webhook POST.
type Split struct {
	Items []Item
	// Errors lists the items that could not be decoded; the rest are unaffected.
	Errors []ItemError
	// UnhandledFields lists change fields this layer does not decode.
	UnhandledFields []string
}

// SplitItems cuts a signature-verified webhook body into one Item per message,
// echo and status. Only a body that is not a whatsapp_business_account payload
// fails outright; a bad item goes to Errors and the others still come out.
func SplitItems(body []byte) (Split, error) {
	var payload wirePayload
	if err := json.Unmarshal(body, &payload); err != nil || payload.Object != objectWABA {
		return Split{}, ErrMalformedPayload
	}
	var out Split
	for i, raw := range payload.Entry {
		path := fmt.Sprintf("entry[%d]", i)
		var entry wireEntry
		if err := json.Unmarshal(raw, &entry); err != nil {
			out.Errors = append(out.Errors, ItemError{Path: path, Err: ErrMalformedItem})
			continue
		}
		for j, rawChange := range entry.Changes {
			out.splitChange(fmt.Sprintf("%s.changes[%d]", path, j), entry.ID, rawChange)
		}
	}
	return out, nil
}

// itemValue is the change value of a single-item body. Metadata stays raw so
// the stored item keeps what Meta sent.
type itemValue struct {
	Metadata      json.RawMessage   `json:"metadata"`
	Contacts      []json.RawMessage `json:"contacts,omitempty"`
	Messages      []json.RawMessage `json:"messages,omitempty"`
	MessageEchoes []json.RawMessage `json:"message_echoes,omitempty"`
	Statuses      []json.RawMessage `json:"statuses,omitempty"`
}

type itemBody struct {
	Object string      `json:"object"`
	Entry  []itemEntry `json:"entry"`
}

type itemEntry struct {
	ID      string       `json:"id"`
	Changes []itemChange `json:"changes"`
}

type itemChange struct {
	Field string    `json:"field"`
	Value itemValue `json:"value"`
}

func (s *Split) splitChange(path, wabaID string, raw json.RawMessage) {
	var change wireChange
	if err := json.Unmarshal(raw, &change); err != nil {
		s.itemError(path)
		return
	}
	if change.Field != fieldMessages && change.Field != fieldEchoes {
		s.UnhandledFields = append(s.UnhandledFields, change.Field)
		return
	}
	var value wireValue
	var rawValue struct {
		Metadata json.RawMessage   `json:"metadata"`
		Contacts []json.RawMessage `json:"contacts"`
	}
	if err := json.Unmarshal(change.Value, &value); err != nil {
		s.itemError(path + ".value")
		return
	}
	if err := json.Unmarshal(change.Value, &rawValue); err != nil {
		s.itemError(path + ".value")
		return
	}
	if len(wabaID) > maxRepeatedBytes || len(rawValue.Metadata) > maxRepeatedBytes {
		s.itemError(path + ".value")
		return
	}
	scope, err := scopeOf(wabaID, rawValue.Metadata, rawValue.Contacts)
	if err != nil {
		s.itemError(path + ".value")
		return
	}
	cut := itemCutter{wabaID: wabaID, field: change.Field, metadata: rawValue.Metadata, contacts: rawValue.Contacts, scope: scope}
	if change.Field == fieldEchoes {
		for k, item := range value.MessageEchoes {
			s.add(cut.message(fmt.Sprintf("%s.value.message_echoes[%d]", path, k), Outbound, item))
		}
		return
	}
	for k, item := range value.Messages {
		s.add(cut.message(fmt.Sprintf("%s.value.messages[%d]", path, k), Inbound, item))
	}
	for k, item := range value.Statuses {
		s.add(cut.status(fmt.Sprintf("%s.value.statuses[%d]", path, k), item))
	}
}

// scopeOf reads the metadata and contacts that seal stores. A repeated key
// makes the typed read differ from the stored bytes, so each item is decoded
// under what its stored body says.
func scopeOf(wabaID string, metadata json.RawMessage, contacts []json.RawMessage) (messageScope, error) {
	scope := messageScope{wabaID: wabaID}
	if len(metadata) > 0 {
		if err := json.Unmarshal(metadata, &scope.meta); err != nil {
			return messageScope{}, err
		}
	}
	entries := make([]wireContact, len(contacts))
	for i, raw := range contacts {
		if err := json.Unmarshal(raw, &entries[i]); err != nil {
			return messageScope{}, err
		}
	}
	scope.contacts = newContactIndex(entries)
	return scope, nil
}

func (s *Split) itemError(path string) {
	s.Errors = append(s.Errors, ItemError{Path: path, Err: ErrMalformedItem})
}

func (s *Split) add(item Item, err *ItemError) {
	if err != nil {
		s.Errors = append(s.Errors, *err)
		return
	}
	s.Items = append(s.Items, item)
}

// itemCutter holds what one change says about each of its items.
type itemCutter struct {
	wabaID   string
	field    string
	metadata json.RawMessage
	contacts []json.RawMessage
	scope    messageScope
}

// message reads one message or echo as Decode does, which gives its number and
// key. The item's body keeps only the contacts entry that read used. Another
// customer's name and number in the same batch are not stored with it.
func (c itemCutter) message(path string, dir Direction, raw json.RawMessage) (Item, *ItemError) {
	msg, contactAt, err := decodeMessage(c.scope, dir, raw)
	if err != nil {
		return Item{}, &ItemError{Path: path, Err: ErrMalformedItem}
	}
	value := itemValue{Messages: []json.RawMessage{raw}}
	if dir == Outbound {
		value = itemValue{MessageEchoes: []json.RawMessage{raw}}
	}
	if contactAt >= 0 {
		value.Contacts = []json.RawMessage{c.contacts[contactAt]}
	}
	item := Item{
		PhoneNumberID: msg.PhoneNumberID, OccurredAt: msg.At, WABAID: msg.WABAID,
		Key: string(msg.Direction) + ":" + msg.ID, Identities: CustomerIdentities(msg),
	}
	return c.seal(path, item, value)
}

// status reads one delivery status as Decode does.
func (c itemCutter) status(path string, raw json.RawMessage) (Item, *ItemError) {
	st, err := decodeStatus(c.scope.meta.PhoneNumberID, raw)
	if err != nil {
		return Item{}, &ItemError{Path: path, Err: ErrMalformedItem}
	}
	item := Item{
		PhoneNumberID: st.PhoneNumberID, WABAID: c.wabaID, Status: true,
		Key: "status:" + st.MessageID + ":" + st.State, Identities: []Identity{{UserID: st.RecipientID}},
	}
	return c.seal(path, item, itemValue{Statuses: []json.RawMessage{raw}})
}

// seal gives the item the single-item body that holds value.
func (c itemCutter) seal(path string, item Item, value itemValue) (Item, *ItemError) {
	value.Metadata = c.metadata
	body, err := json.Marshal(itemBody{Object: objectWABA, Entry: []itemEntry{
		{ID: c.wabaID, Changes: []itemChange{{Field: c.field, Value: value}}},
	}})
	if err != nil {
		return Item{}, &ItemError{Path: path, Err: ErrMalformedItem}
	}
	item.Body = body
	return item, nil
}

// RawSourceID is the raw_capture key of one item. The raw store overwrites on a
// repeated key. So the key names the business number as well as the item. The
// same item sent again lands on its own row and on no other number's row.
func RawSourceID(phoneNumberID, key string) string {
	return phoneNumberID + "|" + key
}

// Identity is one way a customer is known: a phone, or a business-scoped user id
// in the scope of its WhatsApp Business Account.
type Identity struct{ Scope, UserID string }

// CustomerIdentity names the customer of a message as a channel identity of
// provider Provider. A customer with a phone is the phone digits in no scope,
// because phone numbers are global. A customer with only a business-scoped user
// id is that id in the scope of the WhatsApp Business Account. The same id under
// another account is a different customer. Both results are empty when the
// message names neither.
func CustomerIdentity(msg Message) (scope, userID string) {
	if all := CustomerIdentities(msg); len(all) > 0 {
		return all[0].Scope, all[0].UserID
	}
	return "", ""
}

// CustomerIdentities lists every identity the message names for its customer, the
// phone first. A message naming a phone and a BSUID names one customer. Both
// identities must reach the contact, so that an erasure suppresses each.
func CustomerIdentities(msg Message) []Identity {
	var out []Identity
	if msg.CounterpartyPhone != "" {
		out = append(out, Identity{UserID: msg.CounterpartyPhone})
	}
	if msg.CounterpartyUserID != "" {
		out = append(out, Identity{Scope: msg.WABAID, UserID: msg.CounterpartyUserID})
	}
	return out
}
